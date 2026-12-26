package detectors

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultCertWindow is how long before its end a certificate that
// nothing renews is a finding.
const DefaultCertWindow = 14 * 24 * time.Hour

// certRecheck is how often a certificate inside the window is looked at
// again: the Certificate that renews it can change without the Secret
// changing.
const certRecheck = time.Hour

// certUrgentWindow is how long before its end a certificate that nothing
// renews can no longer wait for the digest: what serves it breaks within
// days, and a digest may be read after that.
const certUrgentWindow = 3 * 24 * time.Hour

// certManagerGroup is the API group of cert-manager's Certificate.
const certManagerGroup = "cert-manager.io"

// kindCertificate is cert-manager's Certificate.
const kindCertificate inventory.Kind = "certificate"

func (c Certificate) window() time.Duration {
	if c.Window == 0 {
		return DefaultCertWindow
	}
	return c.Window
}

// expiring is the finding for a Secret's certificate that ends within
// the window and that nothing renews. It also asks for the recheck: at
// the moment the window opens, and then hourly until the end.
func (c Certificate) expiring(
	ctx detection.Context, e inventory.Entity, notAfter time.Time,
) []detection.Finding {
	remaining := notAfter.Sub(ctx.Now)
	window := c.window()
	if window < 0 || e.ID.Kind != kube.KindSecret {
		ctx.RecheckAfter(remaining)
		return nil
	}
	if remaining > window {
		ctx.RecheckAfter(remaining - window)
		return nil
	}
	ctx.RecheckAfter(min(remaining, certRecheck))
	if certificateUse(ctx, e) == certificateUnused {
		return nil
	}
	why, renews := renewalState(ctx, e)
	if renews {
		return nil
	}
	return []detection.Finding{{
		Reason: reasons.TLSCertExpiring, Severity: expiringSeverity(remaining),
		Summary: "Has a certificate that expires on " +
			notAfter.UTC().Format("2006-01-02") + " (" +
			dayCount(notAfter.Sub(ctx.Now)) + ") and " + why,
		Evidence: certificateUsers(ctx, e),
	}}
}

// expiringSeverity is Info, which waits for the digest, until the
// certificate ends within certUrgentWindow.
func expiringSeverity(remaining time.Duration) detection.Severity {
	if remaining <= certUrgentWindow {
		return detection.Warning
	}
	return detection.Info
}

// dayCount is the days left, rounded up: "1 day", "12 days".
func dayCount(d time.Duration) string {
	days := int((d + 24*time.Hour - 1) / (24 * time.Hour))
	if days == 1 {
		return "1 day"
	}
	return strconv.Itoa(days) + " days"
}

// renewalState says what renews the certificate of a Secret. renews is
// true when cert-manager's Certificate for it is healthy, or when that
// cannot be told yet because its kind is not synced.
func renewalState(
	ctx detection.Context, secret inventory.Entity,
) (why string, renews bool) {
	if ctx.Model == nil {
		return "nothing renews it", false
	}
	named := text(secret, kube.AttrCertificateName)
	namespace, name, ok := strings.Cut(named, "/")
	if !ok || name == "" {
		return "nothing renews it", false
	}
	if !ctx.SyncedFor(kindCertificate, reasons.TLSCertExpiring) {
		return "", true
	}
	id := inventory.NewEntityID(certManagerGroup, kindCertificate,
		namespace, name)
	cert, found := ctx.Model.Entity(id)
	if !found {
		return "its cert-manager Certificate " + named +
			" does not exist", false
	}
	if status, _, _ := condition(cert, "Ready"); status != "True" {
		return "cert-manager Certificate " + named + " is not Ready",
			false
	}
	status, _, since := condition(cert, "Issuing")
	if status == "True" && !since.IsZero() &&
		ctx.Now.Sub(since) > certRecheck {
		return "cert-manager Certificate " + named +
			" has been renewing since " +
			since.UTC().Format("2006-01-02"), false
	}
	return "", true
}
