// Package deploy connects saved profiles, project handlers, the FTP client, and journaled engine.
package deploy

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"quickftp/internal/creds"
	"quickftp/internal/projecthandler"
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
}

type Options struct {
	BackupMode       transfer.BackupMode
	DeleteExtra      bool
	IISOfflinePage   string
	IISShutdownDelay time.Duration
}

func (s *Service) DeployProject(ctx context.Context, projectName, connectionName string, opts Options) (deploymentID int64, retErr error) {
	if s == nil || s.DB == nil || s.Credentials == nil {
		return 0, fmt.Errorf("deployment service requires database and credential store")
	}
	project, err := s.DB.GetProjectByName(projectName)
	if err != nil {
		return 0, err
	}
	connection, err := s.DB.GetConnectionByName(connectionName)
	if err != nil {
		return 0, err
	}
	password, err := s.Credentials.GetPassword(connection.CredTargetKey)
	if err != nil {
		return 0, fmt.Errorf("read connection credential: %w", err)
	}
	handler, err := projecthandler.ForType(project.Type)
	if err != nil {
		return 0, err
	}
	excluded, err := projecthandler.ArtifactExcluder(project.ArtifactRulesJSON)
	if err != nil {
		return 0, err
	}
	keep, err := projecthandler.KeepMatcher(project.ArtifactRulesJSON)
	if err != nil {
		return 0, err
	}
	backupRoot := s.BackupRoot
	if backupRoot == "" {
		paths, err := storage.InitAppPaths()
		if err != nil {
			return deploymentID, err
		}
		backupRoot = paths.BackupsDir
	}
	deploymentID, err = s.DB.StartDeployment(project.ID, connection.ID, "")
	if err != nil {
		return deploymentID, err
	}
	defer func() {
		if retErr != nil {
			_ = s.DB.FinishDeployment(deploymentID, "failed", retErr.Error())
		}
	}()
	if s.DeploymentStarted != nil {
		s.DeploymentStarted(deploymentID)
	}
	_ = s.DB.SetDeploymentPhase(deploymentID, "build")

	if s.PhaseLog != nil {
		s.PhaseLog("build")
	}
	artifacts, err := handler.Prepare(ctx, projecthandler.Project{Type: project.Type, LocalPath: project.LocalPath, BuildCommand: project.BuildCommand, OutputRelPath: project.OutputRelPath, ArtifactRulesJSON: project.ArtifactRulesJSON}, s.BuildLog)
	if err != nil {
		return deploymentID, err
	}
	selected := make([]transfer.Artifact, len(artifacts))
	for i, a := range artifacts {
		selected[i] = transfer.Artifact{LocalPath: a.LocalPath, RelativePath: a.RelativePath}
	}
	// Use the target saved with the run, so the record always names the server
	// that was really changed.
	run, err := s.DB.GetDeployment(deploymentID)
	if err != nil {
		return deploymentID, err
	}
	target := *run.Target
	client := newClient(target, password)
	defer client.Close()
	if s.PhaseLog != nil {
		s.PhaseLog("planning")
	}
	engine := transfer.Engine{DB: s.DB, StartedDeploymentID: deploymentID, Client: client, RemoteRoot: target.RemoteRoot, BackupRoot: backupRoot, BackupMode: opts.BackupMode, DeleteExtra: opts.DeleteExtra, Excluded: excluded, Keep: keep, IISOfflinePage: opts.IISOfflinePage, IISShutdownDelay: opts.IISShutdownDelay, OnPhase: s.PhaseLog, OnLog: s.TransferLog, Gate: s.Gate, ConnectionID: connection.ID, ConnectionName: connection.Name, OnFileTransfer: s.TransferFile}
	_, err = engine.Deploy(ctx, project.ID, connection.ID, selected)
	return deploymentID, err
}

func newClient(t storage.RunTarget, password string) *transfer.FTPClient {
	return &transfer.FTPClient{Config: transfer.FTPConfig{Host: t.Host, Port: t.Port, Protocol: t.Protocol, Username: t.Username, Password: password, TLSVerify: t.TLSVerify, ReuseConnection: true}}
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
