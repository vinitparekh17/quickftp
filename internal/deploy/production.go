package deploy

import (
	"errors"
	"fmt"
	"net/textproto"
	"strings"

	"quickftp/internal/storage"
	"quickftp/internal/transfer"
)

// Rules that stop a deployment to production unless an exception is recorded.
const (
	RuleNoBackup    = "no_backup"
	RulePlainFTP    = "plain_ftp"
	RuleCertificate = "unchecked_certificate"
)

var ruleTexts = map[string]string{
	RuleNoBackup:    "there is no backup, so the deployment could not be rolled back",
	RulePlainFTP:    "plain FTP sends the password and all files unencrypted",
	RuleCertificate: "the certificate of the server is not checked, so another server could pose as it",
}

// Rule is a rule for production that the connection breaks.
type Rule struct {
	Key, Text string
	// Exception is nil as long as the rule stops the deployment.
	Exception *storage.ProductionException
}

// ProductionRules returns the rules a deployment without a backup would break on
// this connection. It is empty if the connection is not for production.
func (s *Service) ProductionRules(connectionID int64) ([]Rule, error) {
	connection, err := s.DB.GetConnection(connectionID)
	if err != nil {
		return nil, err
	}
	return s.brokenRules(connection, transfer.WithoutBackup)
}

func (s *Service) brokenRules(c *storage.Connection, mode transfer.BackupMode) ([]Rule, error) {
	if c.Environment != "prod" {
		return nil, nil
	}
	exceptions, err := s.DB.Exceptions(c.ID)
	if err != nil {
		return nil, fmt.Errorf("read the exceptions for production: %w", err)
	}
	var keys []string
	switch {
	case c.Protocol != storage.ProtocolFTPSExplicit:
		keys = append(keys, RulePlainFTP)
	case !c.TLSVerify:
		keys = append(keys, RuleCertificate)
	}
	if mode == transfer.WithoutBackup {
		keys = append(keys, RuleNoBackup)
	}
	rules := make([]Rule, len(keys))
	for i, key := range keys {
		rules[i] = Rule{Key: key, Text: ruleTexts[key]}
		if e, ok := exceptions[key]; ok {
			rules[i].Exception = &e
		}
	}
	return rules, nil
}

// checkProduction returns the exceptions a run uses, or why it must not start.
func (s *Service) checkProduction(c *storage.Connection, a Approval) (string, error) {
	rules, err := s.brokenRules(c, a.BackupMode)
	if err != nil {
		return "", err
	}
	var used []string
	for _, rule := range rules {
		if rule.Exception == nil {
			return "", fmt.Errorf("%s is a production server and %s. Change that, or record an exception with its reason", c.Name, rule.Text)
		}
		used = append(used, fmt.Sprintf("%s. Reason: %s", rule.Text, rule.Exception.Reason))
	}
	if c.Environment == "prod" && !strings.EqualFold(strings.TrimSpace(a.ConfirmedName), strings.TrimSpace(c.Name)) {
		return "", fmt.Errorf("type the name %q to publish to production", c.Name)
	}
	return strings.Join(used, "\n"), nil
}

// explainRefusal adds what usually causes a refusal by Azure App Service, whose
// own replies do not say it.
func explainRefusal(host string, writing bool, err error) error {
	host = strings.ToLower(strings.TrimSpace(host))
	if err == nil || !strings.HasSuffix(host, ".azurewebsites.windows.net") && !strings.HasSuffix(host, ".azurewebsites.net") {
		return err
	}
	var reply *textproto.Error
	if !errors.As(err, &reply) || reply.Code < 500 {
		return err
	}
	switch {
	case reply.Code == 530 || reply.Code == 534:
		return fmt.Errorf("%w. This is an Azure App Service: besides a wrong password, the usual cause is that FTP publishing is switched off, or only allowed with FTPS, in the configuration of the app", err)
	case writing:
		return fmt.Errorf("%w. This is an Azure App Service: the usual causes are that the site runs from a read-only package (setting WEBSITE_RUN_FROM_PACKAGE), or that FTP publishing is switched off in the configuration of the app", err)
	}
	return err
}
