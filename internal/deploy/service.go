// Package deploy connects saved profiles, project handlers, the FTP client, and journaled engine.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"quickftp/internal/creds"
	"quickftp/internal/projecthandler"
	"quickftp/internal/source"
	"quickftp/internal/storage"
	"quickftp/internal/transfer"
)

type Service struct {
	DB                *storage.DB
	Credentials       creds.Store
	BackupRoot        string
	BuildLog          projecthandler.LogFunc
	PhaseLog          func(string)
	DeploymentStarted func(int64)
	TransferLog       func(string, string)
	Gate              *transfer.Gate
	TransferFile      func(deploymentID, connectionID int64, connectionName, remote, local string, total, bytes int64, status, detail string)

	connect func(storage.RunTarget, string) transfer.Client // replaced in tests
}

type Options struct {
	BackupMode       transfer.BackupMode
	DeleteExtra      bool
	IISOfflinePage   string
	IISShutdownDelay time.Duration
}

// Review is a deployment that was prepared and not started. It changed nothing on
// the server.
type Review struct {
	Project    storage.Project
	Connection storage.Connection
	Files      *transfer.Review
	Source     storage.SourceCommit
	// SourceNote says why no commit is recorded.
	SourceNote string
	PreparedAt time.Time
}

// Approval is what the user agreed to after seeing the review.
type Approval struct {
	Options
	// ConfirmedName is the name of the connection, typed by the user for production.
	ConfirmedName string
	// Deletes is the number of files that were listed to be deleted.
	Deletes int
}

// ChangedError means that the server is not as it was reviewed. Nothing was
// written. Review holds the current state for a new decision.
type ChangedError struct {
	Review  *Review
	Changes []string
}

func (e *ChangedError) Error() string {
	return fmt.Sprintf("the server changed after the review: %s", strings.Join(e.Changes, ", "))
}

// Prepare builds the project and lists what a deployment would do. It never
// writes to the server. A failure is recorded as a failed run, so that its
// output stays in the history; the returned ID is 0 if there is no such run.
func (s *Service) Prepare(ctx context.Context, projectName, connectionName string) (review *Review, failedID int64, retErr error) {
	if s == nil || s.DB == nil || s.Credentials == nil {
		return nil, 0, fmt.Errorf("deployment service requires database and credential store")
	}
	project, err := s.DB.GetProjectByName(projectName)
	if err != nil {
		return nil, 0, err
	}
	connection, err := s.DB.GetConnectionByName(connectionName)
	if err != nil {
		return nil, 0, err
	}
	engine, closeClient, err := s.engine(project, connection)
	if err != nil {
		return nil, 0, err
	}
	defer closeClient()
	handler, err := projecthandler.ForType(project.Type)
	if err != nil {
		return nil, 0, err
	}
	review = &Review{Project: *project, Connection: *connection}
	phase := "build"
	engine.OnPhase = func(name string) {
		phase = name
		if s.PhaseLog != nil {
			s.PhaseLog(name)
		}
	}
	defer func() {
		if retErr != nil {
			failedID = s.recordFailure(ctx, review, phase, retErr)
			review = nil
		}
	}()

	engine.OnPhase("build")
	before, sourceErr := source.Read(ctx, project.LocalPath, project.OutputRelPath, false)
	artifacts, err := handler.Prepare(ctx, projecthandler.Project{Type: project.Type, LocalPath: project.LocalPath, BuildCommand: project.BuildCommand, OutputRelPath: project.OutputRelPath, ArtifactRulesJSON: project.ArtifactRulesJSON}, s.BuildLog)
	if sourceErr == nil {
		var after source.Commit
		if after, sourceErr = source.Read(ctx, project.LocalPath, project.OutputRelPath, true); sourceErr == nil {
			after, sourceErr = source.Around(before, after)
			review.Source = storage.SourceCommit(after)
		}
	}
	if sourceErr != nil {
		review.SourceNote = sourceErr.Error()
	}
	if err != nil {
		return review, 0, err
	}
	selected := make([]transfer.Artifact, len(artifacts))
	for i, a := range artifacts {
		selected[i] = transfer.Artifact{LocalPath: a.LocalPath, RelativePath: a.RelativePath}
	}
	if review.Files, err = engine.Prepare(ctx, selected); err != nil {
		return review, 0, explainRefusal(connection.Host, false, err)
	}
	review.PreparedAt = time.Now()
	return review, 0, nil
}

// CheckApproval says whether Execute would refuse the approval at once, without
// connecting to the server.
func (s *Service) CheckApproval(review *Review, approval Approval) error {
	_, _, _, err := s.check(review, &approval)
	return err
}

func (s *Service) check(review *Review, approval *Approval) (*storage.Project, *storage.Connection, string, error) {
	refuse := func(err error) (*storage.Project, *storage.Connection, string, error) { return nil, nil, "", err }
	if review == nil || review.Files == nil {
		return refuse(errors.New("this deployment was not reviewed. Prepare it first"))
	}
	if approval.BackupMode == transfer.WithoutBackup {
		approval.DeleteExtra = false
	}
	project, err := s.DB.GetProjectByName(review.Project.Name)
	if err != nil || !sameProject(*project, review.Project) {
		return refuse(errors.New("the project was changed after the review. Prepare the deployment again"))
	}
	connection, err := s.DB.GetConnection(review.Connection.ID)
	if err != nil || connection.Target() != review.Connection.Target() {
		return refuse(errors.New("the connection was changed after the review. Prepare the deployment again"))
	}
	exceptions, err := s.checkProduction(connection, *approval)
	if err != nil {
		return refuse(err)
	}
	if _, _, deletes, _ := review.Files.Counts(approval.DeleteExtra); deletes != approval.Deletes {
		return refuse(fmt.Errorf("the list showed %d files to delete, but this deployment would delete %d. Prepare it again", approval.Deletes, deletes))
	}
	return project, connection, exceptions, nil
}

// Execute carries out a review. It first checks that the build and the server are
// still as reviewed; if the server is not, it returns a ChangedError.
func (s *Service) Execute(ctx context.Context, review *Review, approval Approval) (deploymentID int64, retErr error) {
	project, connection, exceptions, err := s.check(review, &approval)
	if err != nil {
		return 0, err
	}
	engine, closeClient, err := s.engine(project, connection)
	if err != nil {
		return 0, err
	}
	defer closeClient()
	engine.BackupMode, engine.DeleteExtra = approval.BackupMode, approval.DeleteExtra
	engine.IISOfflinePage, engine.IISShutdownDelay = approval.IISOfflinePage, approval.IISShutdownDelay

	current, changes, err := engine.Recheck(ctx, review.Files)
	if err != nil {
		err = explainRefusal(connection.Host, false, err)
		return s.recordFailure(ctx, review, "discover", err), err
	}
	next := *review
	next.Connection, next.Files = *connection, current
	if len(changes) > 0 {
		next.PreparedAt = time.Now()
		return 0, &ChangedError{Review: &next, Changes: changes}
	}

	deploymentID, err = s.DB.StartDeployment(project.ID, connection.ID, "")
	if err != nil {
		return 0, err
	}
	defer func() {
		if retErr != nil {
			_ = s.DB.FinishDeployment(deploymentID, "failed", retErr.Error())
		}
	}()
	added, replaced, deleted, kept := current.Counts(approval.DeleteExtra)
	if err := s.DB.SetDeploymentSource(deploymentID, review.Source); err != nil {
		return deploymentID, err
	}
	if err := s.DB.SetDeploymentReview(deploymentID, storage.ReviewedFiles{New: added, Replaced: replaced, Deleted: deleted, Kept: kept}, exceptions); err != nil {
		return deploymentID, err
	}
	if s.DeploymentStarted != nil {
		s.DeploymentStarted(deploymentID)
	}
	// The record must name the server that is really changed.
	run, err := s.DB.GetDeployment(deploymentID)
	if err != nil {
		return deploymentID, err
	}
	if run.Target == nil || *run.Target != review.Connection.Target() {
		return deploymentID, errors.New("the connection was changed after the review. Prepare the deployment again")
	}
	engine.StartedDeploymentID = deploymentID
	_, err = engine.Deploy(ctx, project.ID, connection.ID, current)
	return deploymentID, explainRefusal(connection.Host, true, err)
}

func sameProject(a, b storage.Project) bool {
	return a.ID == b.ID && a.Type == b.Type && a.LocalPath == b.LocalPath && a.BuildCommand == b.BuildCommand && a.OutputRelPath == b.OutputRelPath && a.ArtifactRulesJSON == b.ArtifactRulesJSON
}

// recordFailure keeps a deployment that failed before its first step on the
// server, and returns its ID. Cancelling is a decision and leaves no run.
func (s *Service) recordFailure(ctx context.Context, r *Review, phase string, cause error) int64 {
	if ctx.Err() != nil {
		return 0
	}
	id, err := s.DB.StartDeployment(r.Project.ID, r.Connection.ID, "")
	if err != nil {
		return 0
	}
	if s.DeploymentStarted != nil {
		s.DeploymentStarted(id)
	}
	_ = s.DB.SetDeploymentPhase(id, phase)
	_ = s.DB.SetDeploymentSource(id, r.Source)
	_ = s.DB.FinishDeployment(id, "failed", cause.Error())
	return id
}

// engine connects a profile with the transfer engine. Nothing is sent before the
// engine is used.
func (s *Service) engine(project *storage.Project, connection *storage.Connection) (*transfer.Engine, func(), error) {
	password, err := s.Credentials.GetPassword(connection.CredTargetKey)
	if err != nil {
		return nil, nil, fmt.Errorf("read connection credential: %w", err)
	}
	excluded, err := projecthandler.ArtifactExcluder(project.ArtifactRulesJSON)
	if err != nil {
		return nil, nil, err
	}
	keep, err := projecthandler.KeepMatcher(project.ArtifactRulesJSON)
	if err != nil {
		return nil, nil, err
	}
	backupRoot := s.BackupRoot
	if backupRoot == "" {
		paths, err := storage.InitAppPaths()
		if err != nil {
			return nil, nil, err
		}
		backupRoot = paths.BackupsDir
	}
	var client transfer.Client
	closeClient := func() {}
	if s.connect != nil {
		client = s.connect(connection.Target(), password)
	} else {
		ftp := newClient(connection.Target(), password)
		client, closeClient = ftp, func() { _ = ftp.Close() }
		if s.TransferLog != nil {
			ftp.OnNotice = func(line string) { s.TransferLog("stdout", line) }
		}
	}
	return &transfer.Engine{DB: s.DB, Client: client, RemoteRoot: connection.RemoteRoot, BackupRoot: backupRoot, Excluded: excluded, Keep: keep, OnPhase: s.PhaseLog, OnLog: s.TransferLog, Gate: s.Gate, ConnectionID: connection.ID, ConnectionName: connection.Name, OnFileTransfer: s.TransferFile}, closeClient, nil
}

func newClient(t storage.RunTarget, password string) *transfer.FTPClient {
	return &transfer.FTPClient{Config: transfer.FTPConfig{Host: t.Host, Port: t.Port, Protocol: t.Protocol, Username: t.Username, Password: password, TLSVerify: t.TLSVerify, ReuseConnection: true, LendMain: true}}
}

// RollbackPlan says where a rollback would go. When Target was not recorded for
// the run, it is the connection's current server and the user has to confirm it.
type RollbackPlan struct {
	Connection   *storage.Connection
	Target       storage.RunTarget
	ConfirmsHost bool
}

// PlanRollback returns an error that explains why a run cannot be rolled back.
func (s *Service) PlanRollback(d *storage.Deployment) (*RollbackPlan, error) {
	if err := transfer.CheckRollback(s.DB, d); err != nil {
		return nil, err
	}
	if info, err := os.Stat(d.BackupDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the backup folder is missing: %s", d.BackupDir)
	}
	connection, err := s.DB.GetConnection(d.ConnectionID)
	if err != nil {
		return nil, err
	}
	plan := &RollbackPlan{Connection: connection, Target: connection.Target()}
	if d.Target == nil {
		plan.ConfirmsHost = true
		return plan, nil
	}
	if !d.Target.SamePlace(plan.Target) {
		return nil, fmt.Errorf("this run went to %s, but connection %q now points to %s; change the connection back to roll back", d.Target, connection.Name, plan.Target)
	}
	return plan, nil
}

// Rollback undoes a run on the server it was sent to. confirmedHost is the host
// the user agreed to; it is required for runs that have no recorded server.
func (s *Service) Rollback(ctx context.Context, deploymentID int64, confirmedHost string) error {
	if s == nil || s.DB == nil || s.Credentials == nil {
		return fmt.Errorf("deployment service requires database and credential store")
	}
	d, err := s.DB.GetDeployment(deploymentID)
	if err != nil {
		return err
	}
	plan, err := s.PlanRollback(d)
	if err != nil {
		return err
	}
	if plan.ConfirmsHost && !strings.EqualFold(strings.TrimSpace(confirmedHost), strings.TrimSpace(plan.Target.Host)) {
		return fmt.Errorf("the server of deployment %d was not recorded; confirm that it is %s", deploymentID, plan.Target.Host)
	}
	password, err := s.Credentials.GetPassword(plan.Connection.CredTargetKey)
	if err != nil {
		return fmt.Errorf("read connection credential: %w", err)
	}
	client := newClient(plan.Target, password)
	defer client.Close()
	return (&transfer.Engine{DB: s.DB, Client: client, RemoteRoot: plan.Target.RemoteRoot, Gate: s.Gate, ConnectionID: plan.Connection.ID, ConnectionName: plan.Connection.Name, OnFileTransfer: s.TransferFile}).Rollback(ctx, deploymentID)
}
