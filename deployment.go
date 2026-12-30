package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"quickftp/internal/deploy"
	"quickftp/internal/storage"
	"quickftp/internal/transfer"
)

// CommitDTO is the git commit a build comes from. Hash is empty if unknown.
type CommitDTO struct {
	Hash    string `json:"hash"`
	Branch  string `json:"branch"`
	Subject string `json:"subject"`
	Dirty   bool   `json:"dirty"` // there were changes that are not in the commit
}

// ReviewedDTO counts the files on an approved list.
type ReviewedDTO struct {
	New      int `json:"new"`
	Replaced int `json:"replaced"`
	Deleted  int `json:"deleted"`
	Kept     int `json:"kept"`
}

// ReviewDTO is a prepared deployment that has not changed anything yet.
type ReviewDTO struct {
	ID           int64           `json:"id"`
	ProjectID    int64           `json:"projectId"`
	ConnectionID int64           `json:"connectionId"`
	PreparedAt   string          `json:"preparedAt"`
	Files        []ReviewFileDTO `json:"files"`
	Commit       CommitDTO       `json:"commit"`
	CommitNote   string          `json:"commitNote"` // why there is no commit
	// Changes is what was different on the server when an earlier review was started.
	Changes []string `json:"changes"`
}

type ReviewFileDTO struct {
	Path   string `json:"path"`
	Change string `json:"change"` // new, replaced or extra
	Size   int64  `json:"size"`
	// ServerSize and Modified describe the file that is on the server now.
	ServerSize int64  `json:"serverSize"`
	Modified   string `json:"modified"`
	// Deletable is true for extra files that no rule protects.
	Deletable bool   `json:"deletable"`
	Protected string `json:"protected"` // keep, excluded, same_name or empty
}

// ApprovalDTO is what the user agreed to after seeing the review.
type ApprovalDTO struct {
	BackupMode       transfer.BackupMode `json:"backupMode"`
	DeleteExtra      bool                `json:"deleteExtra"`
	Deletes          int                 `json:"deletes"`       // files that were listed to be deleted
	ConfirmedName    string              `json:"confirmedName"` // typed by the user for production
	IISOfflinePage   string              `json:"iisOfflinePage"`
	IISShutdownDelay int                 `json:"iisShutdownDelay"` // milliseconds
}

// ProductionRuleDTO is a rule for production that a connection breaks.
type ProductionRuleDTO struct {
	Key  string `json:"key"` // no_backup, plain_ftp or unchecked_certificate
	Text string `json:"text"`
	// Reason is empty as long as the rule stops deployments.
	Reason     string `json:"reason"`
	RecordedAt string `json:"recordedAt"`
}

// reviewedDeployment waits for the decision of the user. The output of its build
// belongs to the run that may follow.
type reviewedDeployment struct {
	id     int64
	review *deploy.Review
	output []storage.DeploymentLog
}

// maxPreparedOutput bounds the build output that is held before a run exists.
const maxPreparedOutput = 20000

// deployResult is a run, or a review that needs a decision.
type deployResult struct {
	runID   int64
	review  *deploy.Review
	changes []string
}

// PrepareDeploy builds a project and compares it with the server in the
// background. It ends with deploy:prepared and never writes to the server.
func (a *App) PrepareDeploy(projectName, connectionName string) error {
	return a.deployInBackground(map[string]interface{}{"project": projectName, "connection": connectionName, "preparing": true}, nil, func(ctx context.Context, service *deploy.Service) (deployResult, error) {
		review, failedID, err := service.Prepare(ctx, projectName, connectionName)
		return deployResult{runID: failedID, review: review}, err
	})
}

// StartDeploy carries out a review that the user approved. If the server changed
// in the meantime, it writes nothing and ends with deploy:prepared again.
func (a *App) StartDeploy(reviewID int64, approval ApprovalDTO) error {
	a.deployMu.Lock()
	reviewed := a.reviewed
	a.deployMu.Unlock()
	if reviewed == nil || reviewed.id != reviewID {
		return errors.New("this review is no longer valid. Prepare the deployment again")
	}
	agreed := deploy.Approval{
		Options: deploy.Options{
			BackupMode:       approval.BackupMode,
			DeleteExtra:      approval.DeleteExtra,
			IISOfflinePage:   approval.IISOfflinePage,
			IISShutdownDelay: time.Duration(approval.IISShutdownDelay) * time.Millisecond,
		},
		ConfirmedName: approval.ConfirmedName,
		Deletes:       approval.Deletes,
	}
	if err := a.service.CheckApproval(reviewed.review, agreed); err != nil {
		return err
	}
	started := map[string]interface{}{
		"project": reviewed.review.Project.Name, "connection": reviewed.review.Connection.Name, "preparing": false,
		"backupMode": agreed.BackupMode, "deleteExtra": agreed.DeleteExtra && agreed.BackupMode != transfer.WithoutBackup,
	}
	return a.deployInBackground(started, reviewed, func(ctx context.Context, service *deploy.Service) (deployResult, error) {
		id, err := service.Execute(ctx, reviewed.review, agreed)
		var changed *deploy.ChangedError
		if errors.As(err, &changed) {
			return deployResult{review: changed.Review, changes: changed.Changes}, nil
		}
		return deployResult{runID: id}, err
	})
}

// DiscardReview forgets a prepared deployment that is not wanted any more.
func (a *App) DiscardReview(reviewID int64) {
	a.deployMu.Lock()
	defer a.deployMu.Unlock()
	if a.reviewed != nil && a.reviewed.id == reviewID {
		a.reviewed = nil
	}
}

// deployInBackground runs one piece of work at a time and reports it with events.
// Whatever was reviewed before is used up by it. started describes the work.
func (a *App) deployInBackground(started map[string]interface{}, from *reviewedDeployment, work func(context.Context, *deploy.Service) (deployResult, error)) error {
	a.deployMu.Lock()
	if a.closing || a.deployCancel != nil {
		a.deployMu.Unlock()
		return errors.New("a deployment is already running")
	}
	if from != nil && a.reviewed != from {
		a.deployMu.Unlock()
		return errors.New("this review is no longer valid. Prepare the deployment again")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.deployCancel = cancel
	a.preparing = from == nil
	a.reviewed = nil
	a.deployWorkers.Add(1)
	service := *a.service
	a.deployMu.Unlock()

	// Until there is a run, its output is collected here.
	var (
		mu     sync.Mutex
		runID  int64
		output []storage.DeploymentLog
	)
	if from != nil {
		output = from.output
	}
	persist := func(err error) {
		if err != nil {
			wailsRuntime.LogError(a.ctx, "Could not persist deployment log: "+err.Error())
		}
	}
	recordLog := func(stream, line string) {
		mu.Lock()
		id := runID
		if id > 0 {
			persist(a.db.AppendDeploymentLog(id, stream, line))
		} else {
			if len(output) >= maxPreparedOutput {
				output = slices.Clone(output[maxPreparedOutput/10:])
			}
			output = append(output, storage.DeploymentLog{Stream: stream, Line: line})
		}
		mu.Unlock()
		wailsRuntime.EventsEmit(a.ctx, "deploy:log", map[string]interface{}{"deploymentId": id, "stream": stream, "line": line})
	}
	service.BuildLog = recordLog
	service.TransferLog = recordLog
	service.DeploymentStarted = func(id int64) {
		mu.Lock()
		runID = id
		persist(a.db.AppendDeploymentLogs(id, output))
		output = nil
		mu.Unlock()
		a.activeRun.Store(id)
		wailsRuntime.EventsEmit(a.ctx, "deploy:recorded", map[string]interface{}{"deploymentId": id})
	}
	service.PhaseLog = func(phase string) {
		wailsRuntime.EventsEmit(a.ctx, "deploy:phase", map[string]interface{}{"phase": phase})
	}

	go func() {
		defer a.deployWorkers.Done()
		wailsRuntime.EventsEmit(a.ctx, "deploy:started", started)
		result, err := work(ctx, &service)
		if err != nil {
			recordLog("stderr", err.Error())
		}
		cancelled := ctx.Err() == context.Canceled

		// Free the way before the events, because the user can go on at once.
		cancel()
		a.activeRun.Store(0)
		a.deployMu.Lock()
		a.deployCancel, a.preparing = nil, false
		var next *reviewedDeployment
		if err == nil && result.review != nil && !a.closing {
			a.reviewID++
			next = &reviewedDeployment{id: a.reviewID, review: result.review, output: output}
			a.reviewed = next
		}
		a.deployMu.Unlock()

		switch {
		case next != nil:
			wailsRuntime.EventsEmit(a.ctx, "deploy:prepared", reviewToDTO(next, result.changes))
		case err == nil:
			wailsRuntime.EventsEmit(a.ctx, "deploy:complete", map[string]interface{}{"deploymentId": result.runID})
		default:
			event := "deploy:error"
			if cancelled {
				event = "deploy:cancelled"
			}
			wailsRuntime.EventsEmit(a.ctx, event, map[string]interface{}{"deploymentId": result.runID, "error": err.Error()})
		}
	}()
	return nil
}

// GetProductionRules returns the rules this connection breaks, or would break
// without a backup. It is empty if the connection is not for production.
func (a *App) GetProductionRules(connectionID int64) ([]ProductionRuleDTO, error) {
	rules, err := a.service.ProductionRules(connectionID)
	if err != nil {
		return nil, err
	}
	out := make([]ProductionRuleDTO, len(rules))
	for i, rule := range rules {
		out[i] = ProductionRuleDTO{Key: rule.Key, Text: rule.Text}
		if rule.Exception != nil {
			out[i].Reason, out[i].RecordedAt = rule.Exception.Reason, rule.Exception.CreatedAt.Format(time.RFC3339)
		}
	}
	return out, nil
}

// SetProductionException records why a rule may be broken on this server. An
// empty reason removes the exception.
func (a *App) SetProductionException(connectionID int64, rule, reason string) ([]ProductionRuleDTO, error) {
	var err error
	if reason == "" {
		err = a.db.RemoveException(connectionID, rule)
	} else {
		err = a.db.AllowException(connectionID, rule, reason)
	}
	if err != nil {
		return nil, err
	}
	return a.GetProductionRules(connectionID)
}

func reviewToDTO(r *reviewedDeployment, changes []string) ReviewDTO {
	dto := ReviewDTO{
		ID: r.id, ProjectID: r.review.Project.ID, ConnectionID: r.review.Connection.ID,
		PreparedAt: r.review.PreparedAt.Format(time.RFC3339),
		Files:      make([]ReviewFileDTO, len(r.review.Files.Files)),
		Commit:     CommitDTO(r.review.Source), CommitNote: r.review.SourceNote,
		Changes: append([]string{}, changes...),
	}
	for i, f := range r.review.Files.Files {
		file := ReviewFileDTO{Path: f.Path, Change: string(f.Change), Size: f.Size, Deletable: f.Deletable(), Protected: string(f.Protected)}
		if f.OnServer != nil {
			file.ServerSize = f.OnServer.Size
			if f.OnServer.Modified != nil {
				file.Modified = f.OnServer.Modified.Format(time.RFC3339)
			}
		}
		dto.Files[i] = file
	}
	return dto
}
