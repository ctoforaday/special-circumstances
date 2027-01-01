package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/claudedir"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// WHAT THIS RUN IS BILLED TO, recorded because the run had no way to say.
//
// run-config.json records the topic, the tiers, the run's terms and which hook binaries were
// installed. It did not record the one fact that decides who PAYS, so "which account is this on"
// was unanswerable from the record and surfaced only as a failure.
//
// MEASURED, and it cost real money. `scripts/universe.sh` isolates CLAUDE_CONFIG_DIR so a smoke
// run cannot install its plugins into the operator's real config — correct — but the credential
// lives in that directory too, so the SUBSCRIPTION was isolated with it and `claude -p` fell
// through to a console profile in a different organization, billed in credits. Every run reports
// a dollar figure whichever way it authenticated, so ~$21 a run read as telemetry rather than as a
// bill for months. It became visible when a run died mid-debate on "Credit balance is too low",
// thirty-five minutes and $7.09 in, with no outcome row. The identity is a field of the run's
// configuration, record.BillingIdentity.

// LentSubscriptionEnv names the variable a launcher STATES the plan in when the process that runs
// setup cannot read it.
//
// A launcher that isolates the config directory and lends the session an access token in the
// client's environment leaves setup with nothing to read: the directory holds no credential file,
// and the client passes the token variable to no tool's shell (both halves are held live by
// hookcore's asymmetry row `bash-oauth-token-stripping`). An ordinary variable does reach that
// shell, so the launcher that lent the token says what the credential file it read the token from,
// and the account file beside it, say about the plan: one JSON object of lentSubscription's three
// keys. No token and no part of one belongs in it, and a key the object does not declare refuses
// the whole statement.
//
// IT IS A STATEMENT, AND SETUP TREATS IT AS ONE. Anyone can set a variable, so setup consults it
// only where the config directory holds no credential file, reports the plan as stated by this
// variable rather than as read, and records beside the stated plan that it read no credential
// (record.BillingIdentity.Stated).
const LentSubscriptionEnv = "FEOV_LENT_SUBSCRIPTION"

// lentSubscription is what LentSubscriptionEnv holds: the non-secret plan facts of the login a
// token was lent from, under the names the client's own files give them.
type lentSubscription struct {
	BillingType      string `json:"billingType"`
	SubscriptionType string `json:"subscriptionType"`
	RateLimitTier    string `json:"rateLimitTier"`
}

// readLentSubscription reads the launcher's statement. set is false where the variable is absent,
// and an error says why a statement that is there was not taken: it does not decode as one object
// of the declared keys with nothing after it, or it names no subscription type. A credential that
// names no subscription type is the signature of an API-billed profile, and a statement is held to
// the same reading.
func readLentSubscription() (s lentSubscription, set bool, err error) {
	raw, set := os.LookupEnv(LentSubscriptionEnv)
	if !set {
		return s, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return lentSubscription{}, true, fmt.Errorf("%s is set and does not decode as the plan a launcher states: %w", LentSubscriptionEnv, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return lentSubscription{}, true, fmt.Errorf("%s is set and holds content after the plan it states", LentSubscriptionEnv)
	}
	if s.SubscriptionType == "" {
		return lentSubscription{}, true, fmt.Errorf("%s is set and names no subscription type", LentSubscriptionEnv)
	}
	return s, true, nil
}

// ReadBillingIdentity resolves the account the run will answer to, from the same files the CLI
// authenticates with, and, where the config directory holds no credential file, from the plan a
// launcher states in LentSubscriptionEnv. It never fails the setup: a run whose billing cannot be
// read is a run that says so, not one that refuses to start.
//
// THE FILE SETUP CAN READ IS THE STRONGER FACT. A credential file that is there decides the plan
// whatever the variable says, one that is there and cannot be read or parsed leaves the plan
// unknown, and a billing type the account file names is kept over a stated one.
func ReadBillingIdentity() record.BillingIdentity {
	b := record.BillingIdentity{}
	home, _ := os.UserHomeDir()
	cfg := claudedir.ConfigDir(os.Getenv, home)
	if os.Getenv("CLAUDE_CONFIG_DIR") != "" {
		b.ConfigDir, b.Isolated = cfg, cfg != claudedir.ConfigDir(func(string) string { return "" }, home)
	}

	// The credential says which PLAN is in force. Only the non-secret fields are read.
	var creds struct {
		OAuth struct {
			SubscriptionType string `json:"subscriptionType"`
			RateLimitTier    string `json:"rateLimitTier"`
		} `json:"claudeAiOauth"`
	}
	raw, credErr := os.ReadFile(filepath.Join(cfg, ".credentials.json"))
	if credErr != nil {
		b.Unreadable = "no credential in the config directory: " + credErr.Error()
	} else if err := json.Unmarshal(raw, &creds); err != nil {
		b.Unreadable = "the credential could not be parsed: " + err.Error()
	} else {
		b.SubscriptionType, b.RateLimitTier = creds.OAuth.SubscriptionType, creds.OAuth.RateLimitTier
	}

	// The account file says which ORGANIZATION and how it is paid for.
	var acct struct {
		OAuthAccount struct {
			AccountUUID      string `json:"accountUuid"`
			OrganizationUUID string `json:"organizationUuid"`
			BillingType      string `json:"billingType"`
		} `json:"oauthAccount"`
	}
	if raw, err := os.ReadFile(filepath.Join(cfg, ".claude.json")); err == nil {
		if json.Unmarshal(raw, &acct) == nil {
			b.Account = acct.OAuthAccount.AccountUUID
			b.Organization = acct.OAuthAccount.OrganizationUUID
			b.BillingType = acct.OAuthAccount.BillingType
		}
	}

	// No credential file at all is the one case a launcher's statement speaks to. Unreadable keeps
	// saying that setup read none, which is what marks the plan beside it as stated.
	if errors.Is(credErr, fs.ErrNotExist) {
		stated, set, err := readLentSubscription()
		switch {
		case err != nil:
			b.Unreadable += "; " + err.Error()
		case set:
			b.SubscriptionType, b.RateLimitTier = stated.SubscriptionType, stated.RateLimitTier
			if b.BillingType == "" {
				b.BillingType = stated.BillingType
			}
		}
	}
	return b
}
