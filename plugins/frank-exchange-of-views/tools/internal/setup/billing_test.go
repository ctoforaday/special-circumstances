package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// noLentSubscription takes the launcher's statement out of the test's environment, whatever the
// shell that started the test holds, and puts back what was there when the test ends.
func noLentSubscription(t *testing.T) {
	t.Helper()
	t.Setenv(LentSubscriptionEnv, "")
	if err := os.Unsetenv(LentSubscriptionEnv); err != nil {
		t.Fatal(err)
	}
}

// lentMax is the statement a launcher makes for a login on a subscription.
const lentMax = `{"billingType":"stripe_subscription","rateLimitTier":"default_claude_max_20x","subscriptionType":"max"}`

// notOnASubscription is the whole warning for an isolated config directory that holds no credential
// file, as setup prints it where nothing states a plan.
func notOnASubscription(dir string) string {
	return "run-setup: THIS RUN IS NOT ON A SUBSCRIPTION.\n" +
		"  The config directory is " + dir + ", which carries no subscription credential;\n" +
		"  the CLI will authenticate however else it can, which may be an API profile billed in CREDITS.\n" +
		"  no credential in the config directory: open " + filepath.Join(dir, ".credentials.json") + ": no such file or directory\n" +
		"  A full run costs real money on that path. Point CLAUDE_CONFIG_DIR at a directory\n" +
		"  holding your credential, or accept the charge deliberately.\n"
}

func writeCfg(t *testing.T, dir, creds, acct string) {
	t.Helper()
	if creds != "" {
		if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(creds), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if acct != "" {
		if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(acct), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// THE RUN RECORDS WHICH BILL IT IS ON, and no part of the credential comes with it.
func TestBillingIdentityRecordsThePlanAndNoSecret(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir,
		`{"claudeAiOauth":{"accessToken":"SECRET-TOKEN-VALUE","refreshToken":"SECRET-REFRESH","subscriptionType":"max","rateLimitTier":"default_claude_max_20x"}}`,
		`{"oauthAccount":{"accountUuid":"acct-1","organizationUuid":"org-1","billingType":"stripe_subscription"}}`)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)

	b := ReadBillingIdentity()
	if !b.Subscription() {
		t.Errorf("a stripe_subscription account does not read as a subscription: %+v", b)
	}
	for _, want := range []string{b.SubscriptionType, b.RateLimitTier, b.Organization, b.BillingType} {
		if want == "" {
			t.Errorf("a field the console page is found by is empty: %+v", b)
		}
	}
	// THE CREDENTIAL MUST NOT TRAVEL. run-config.json is written into a run directory that is
	// archived and re-read by every later audit, so a token landing here would outlive the
	// container it was issued in.
	blob := b.ConfigDir + b.BillingType + b.SubscriptionType + b.RateLimitTier + b.Organization + b.Account + b.Unreadable
	for _, secret := range []string{"SECRET-TOKEN-VALUE", "SECRET-REFRESH"} {
		if strings.Contains(blob, secret) {
			t.Errorf("the recorded identity carries %q — a credential must never become a record", secret)
		}
	}
}

// AN ISOLATED CONFIG WITH NO CREDENTIAL IS THE DEFECT, and it must be loud rather than absent.
// This is the shape scripts/universe.sh had: plugins isolated correctly, the subscription isolated
// with them, and the CLI quietly authenticating against a console profile billed in credits.
func TestAnIsolatedConfigWithNoSubscriptionSaysSoLoudly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir) // no credential at all
	noLentSubscription(t)

	b := ReadBillingIdentity()
	if b.Subscription() {
		t.Error("a config with no credential reports as a subscription — the safe direction is not knowing")
	}
	if !b.Isolated {
		t.Errorf("an explicit CLAUDE_CONFIG_DIR does not read as isolated: %+v", b)
	}
	if b.Unreadable == "" {
		t.Error("nothing says WHY no account was found, so the absence reads like a blank field")
	}

	var out, errb bytes.Buffer
	reportBilling(b, &out, &errb)
	msg := errb.String()
	for _, want := range []string{"NOT ON A SUBSCRIPTION", "CREDITS", dir} {
		if !strings.Contains(msg, want) {
			t.Errorf("the warning does not say %q, so an operator learns it from the bill instead:\n%s", want, msg)
		}
	}
	if out.Len() > 0 {
		t.Errorf("the not-a-subscription case wrote to stdout, where a log tail may not show it:\n%s", out.String())
	}
	if runtimeNamesAMissingFileThisWay(t, dir) && msg != notOnASubscription(dir) {
		t.Errorf("the warning is\n%s\nwant\n%s", msg, notOnASubscription(dir))
	}
}

// runtimeNamesAMissingFileThisWay reports whether opening a file that is not there fails with the
// text notOnASubscription quotes; the operating system words it, and the whole-warning comparison
// holds where it words it so.
func runtimeNamesAMissingFileThisWay(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.ReadFile(filepath.Join(dir, ".credentials.json"))
	return err != nil && strings.HasSuffix(err.Error(), ": no such file or directory")
}

// AND THE HEALTHY CASE STILL SAYS WHAT IT IS. A run that prints nothing leaves the operator with
// the same question the silence caused.
func TestASubscriptionRunStatesWhatItBillsTo(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, `{"claudeAiOauth":{"subscriptionType":"max","rateLimitTier":"t"}}`,
		`{"oauthAccount":{"billingType":"stripe_subscription"}}`)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)

	var out, errb bytes.Buffer
	reportBilling(ReadBillingIdentity(), &out, &errb)
	if !strings.Contains(out.String(), "stripe_subscription") {
		t.Errorf("a subscription run does not say what it bills to:\n%s", out.String())
	}
	if errb.Len() > 0 {
		t.Errorf("a healthy run warned anyway, which is how a warning stops being read:\n%s", errb.String())
	}
}

// A LAUNCHER THAT LENT A SUBSCRIPTION SAYS SO, AND SETUP REPEATS IT AS A STATEMENT. The config
// directory is isolated and holds no credential file, which without the statement is the warning
// above; with it, setup prints the plan, names the variable it was told in, and says it read no
// credential, so the line never passes for a credential setup found.
func TestALentSubscriptionIsReportedAsStatedAndNotWarnedAbout(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(LentSubscriptionEnv, lentMax)

	b := ReadBillingIdentity()
	if !b.Subscription() || !b.Stated() {
		t.Fatalf("a stated subscription reads as subscription=%v stated=%v: %+v", b.Subscription(), b.Stated(), b)
	}
	if b.BillingType != "stripe_subscription" || b.SubscriptionType != "max" || b.RateLimitTier != "default_claude_max_20x" {
		t.Errorf("the identity does not carry the three stated facts: %+v", b)
	}
	if !strings.Contains(b.Unreadable, "no credential in the config directory") {
		t.Errorf("the record does not say setup read no credential, so a stated plan reads like a read one: %+v", b)
	}

	var out, errb bytes.Buffer
	reportBilling(b, &out, &errb)
	want := "run-setup: billing to stripe_subscription (max), as " + LentSubscriptionEnv + " states; " + dir + " holds no credential file to read\n"
	if out.String() != want {
		t.Errorf("setup prints\n%swant\n%s", out.String(), want)
	}
	if errb.Len() > 0 {
		t.Errorf("a run on a lent subscription is warned about, which stops a lead that may not bill an API:\n%s", errb.String())
	}
}

// THE FILE SETUP CAN READ IS THE STRONGER FACT. Beside a credential file the statement changes
// nothing: the plan is the file's, and the line says it was read from the directory.
func TestACredentialSetupReadsOutranksAStatedPlan(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, `{"claudeAiOauth":{"subscriptionType":"pro","rateLimitTier":"t"}}`,
		`{"oauthAccount":{"billingType":"stripe_subscription"}}`)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(LentSubscriptionEnv, lentMax)

	b := ReadBillingIdentity()
	if b.Stated() || b.SubscriptionType != "pro" || b.RateLimitTier != "t" {
		t.Errorf("a statement overrode the credential file setup read: %+v", b)
	}
	var out, errb bytes.Buffer
	reportBilling(b, &out, &errb)
	if want := "run-setup: billing to stripe_subscription (pro), from " + dir + "\n"; out.String() != want {
		t.Errorf("setup prints\n%swant\n%s", out.String(), want)
	}
}

// A billing type the account file names is kept over a stated one, for the same reason.
func TestABillingTypeTheAccountFileNamesOutranksAStatedOne(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "", `{"oauthAccount":{"billingType":"from-the-account-file"}}`)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(LentSubscriptionEnv, lentMax)

	if b := ReadBillingIdentity(); b.BillingType != "from-the-account-file" || b.SubscriptionType != "max" {
		t.Errorf("want the account file's billing type beside the stated plan: %+v", b)
	}
}

// A CREDENTIAL FILE THAT IS THERE AND DOES NOT READ LEAVES THE PLAN UNKNOWN. The statement speaks to
// a directory that holds no credential file; a broken one is a different fact and keeps its warning.
func TestAStatedPlanDoesNotCoverACredentialThatCannotBeParsed(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, `{"claudeAiOauth":`, "")
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(LentSubscriptionEnv, lentMax)

	b := ReadBillingIdentity()
	var out, errb bytes.Buffer
	reportBilling(b, &out, &errb)
	if b.Subscription() || out.Len() > 0 || !strings.Contains(errb.String(), "NOT ON A SUBSCRIPTION") {
		t.Errorf("a statement stood in for a credential that could not be parsed: %+v\nstdout:\n%s\nstderr:\n%s", b, out.String(), errb.String())
	}
}

// A STATEMENT THAT CANNOT BE TAKEN IS SAID, NEVER READ AS ABSENT AND NEVER READ AS A PLAN. Each row
// keeps the whole warning and adds why the variable was not taken; a key the statement does not
// declare refuses it, so a token pasted into it is neither recorded nor printed.
func TestAStatementSetupCannotTakeKeepsTheWarningAndSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct{ value, why string }{
		"empty":                {"", "does not decode"},
		"not json":             {"max", "does not decode"},
		"an array":             {`["max"]`, "does not decode"},
		"an undeclared key":    {`{"subscriptionType":"max","accessToken":"SECRET-TOKEN-VALUE"}`, "does not decode"},
		"two objects":          {lentMax + lentMax, "holds content after"},
		"no subscription type": {`{"billingType":"stripe_subscription"}`, "names no subscription type"},
		"null":                 {"null", "names no subscription type"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			t.Setenv(LentSubscriptionEnv, tc.value)

			b := ReadBillingIdentity()
			if b.Subscription() || b.Stated() || b.BillingType != "" || b.RateLimitTier != "" {
				t.Errorf("a statement setup cannot take still filled the identity: %+v", b)
			}
			var out, errb bytes.Buffer
			reportBilling(b, &out, &errb)
			msg := errb.String()
			for _, want := range []string{"NOT ON A SUBSCRIPTION", "no credential in the config directory", LentSubscriptionEnv + " is set and " + tc.why} {
				if !strings.Contains(msg, want) {
					t.Errorf("the warning does not say %q:\n%s", want, msg)
				}
			}
			if out.Len() > 0 || strings.Contains(msg+b.Unreadable, "SECRET-TOKEN-VALUE") {
				t.Errorf("stdout:\n%s\nstderr:\n%s", out.String(), msg)
			}
		})
	}
}

// SETUP ITSELF READS THE STATEMENT, PRINTS IT AND RECORDS IT. The three facts and the reason no
// credential was read go into inputs/run-config.json, where Stated tells a later reader the plan
// was told to setup, and the file holds nothing of the statement but those facts.
func TestSetupPrintsAndRecordsALentSubscription(t *testing.T) {
	cfg, runDir := runCfg(t, reports(strconv.Itoa(record.EventSchema)))
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(LentSubscriptionEnv, lentMax)
	var out, errb bytes.Buffer
	if code := Run(cfg, &out, &errb); code != 0 {
		t.Fatalf("setup exit %d:\n%s", code, errb.String())
	}
	line := "run-setup: billing to stripe_subscription (max), as " + LentSubscriptionEnv + " states; " + dir + " holds no credential file to read\n"
	if !strings.Contains(out.String(), line) {
		t.Errorf("setup's output does not hold\n%sin\n%s", line, out.String())
	}
	if strings.Contains(errb.String(), "NOT ON A SUBSCRIPTION") {
		t.Errorf("setup warns about a run on a lent subscription:\n%s", errb.String())
	}
	run, err := record.OpenRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	rc, err := record.ReadRunConfig(run)
	if err != nil || rc == nil {
		t.Fatalf("the run's configuration does not read back: %v", err)
	}
	want := record.BillingIdentity{ConfigDir: dir, Isolated: true, BillingType: "stripe_subscription",
		SubscriptionType: "max", RateLimitTier: "default_claude_max_20x", Unreadable: rc.Billing.Unreadable}
	if rc.Billing != want || !rc.Billing.Stated() {
		t.Errorf("the recorded identity is %+v (stated=%v), want %+v", rc.Billing, rc.Billing.Stated(), want)
	}
}

// AND WITH NO STATEMENT SETUP ITSELF STILL WARNS, on stderr, and records no plan.
func TestSetupWarnsWhereNothingStatesAPlan(t *testing.T) {
	cfg, runDir := runCfg(t, reports(strconv.Itoa(record.EventSchema)))
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	noLentSubscription(t)
	var out, errb bytes.Buffer
	if code := Run(cfg, &out, &errb); code != 0 {
		t.Fatalf("setup exit %d:\n%s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "run-setup: THIS RUN IS NOT ON A SUBSCRIPTION.") || strings.Contains(out.String(), "billing to") {
		t.Errorf("stdout:\n%s\nstderr:\n%s", out.String(), errb.String())
	}
	run, err := record.OpenRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if rc, err := record.ReadRunConfig(run); err != nil || rc == nil || rc.Billing.Subscription() || rc.Billing.Stated() {
		t.Errorf("the recorded identity names a plan nobody read or stated: %+v, %v", rc, err)
	}
}
