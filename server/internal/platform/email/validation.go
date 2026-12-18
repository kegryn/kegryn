package email

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var templateNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func validateData(name string, data Data) error {
	if !templateNamePattern.MatchString(name) {
		return fmt.Errorf("invalid template name")
	}
	if data.ExpiresAt.IsZero() {
		return fmt.Errorf("email expiry is required")
	}
	switch name {
	case TemplateWelcome:
		if !ValidURL(data.ConsoleURL) {
			return fmt.Errorf("invalid console URL")
		}
	case TemplateNewSignIn, TemplatePasswordCreated, TemplatePasswordChanged, TemplatePasswordReset, TemplateEmailChanged:
		if !requiredTime(data.DetectedAt) || !ValidURL(data.ConsoleURL) || (name == TemplateNewSignIn && !requiredText(data.Device)) {
			return fmt.Errorf("invalid account security data")
		}
	case TemplateAccountDisabled:
		if !requiredTime(data.DetectedAt) {
			return fmt.Errorf("missing account disable time")
		}
	case TemplateMemberRemoved, TemplateOrganizationDeleted:
		if !requiredText(data.Organization) || !requiredTime(data.DetectedAt) {
			return fmt.Errorf("invalid organization notice")
		}
	case TemplateInvitationAccepted, TemplateOwnershipTransferred, TemplateRoleChanged:
		if !requiredText(data.Organization) || !requiredTime(data.DetectedAt) || !ValidURL(data.ConsoleURL) {
			return fmt.Errorf("invalid membership notice")
		}
		if name == TemplateRoleChanged {
			if !requiredText(data.Role) {
				return fmt.Errorf("missing new role")
			}
		} else if !requiredText(data.Name) {
			return fmt.Errorf("missing member name")
		}
	case TemplateLowBalance, TemplateBalanceExhausted, TemplateCreditsAdded, TemplateRechargeFailed,
		TemplateRechargeSuspended, TemplateSpendingWarning, TemplateSpendingLimit, TemplatePaymentFailed,
		TemplateGracePeriodEnding, TemplatePlanChanged:
		return validateBilling(name, data)
	case TemplateAccountDeletion:
		if !requiredText(data.Name) || !requiredTime(data.DeletedAt) {
			return fmt.Errorf("invalid account deletion data")
		}
	case TemplateOrganizationInvitation:
		if !requiredText(data.Organization, data.Inviter, data.Role) || !ValidURL(data.AcceptURL) {
			return fmt.Errorf("invalid invitation data")
		}
	case TemplateRuntimeUnavailable:
		if !requiredText(data.Organization, data.Runtime) || !requiredTime(data.DetectedAt) || !ValidURL(data.RuntimeURL) {
			return fmt.Errorf("invalid runtime notification data")
		}
	case TemplateSecurityAlert:
		if !requiredText(data.Organization, data.Event) || !requiredTime(data.DetectedAt) || !ValidURL(data.SecurityURL) {
			return fmt.Errorf("invalid security alert data")
		}
	case TemplateStorageUnavailable:
		if !requiredText(data.Organization, data.Storage) || !requiredTime(data.DetectedAt) || !ValidURL(data.StorageURL) {
			return fmt.Errorf("invalid storage notification data")
		}
	case TemplateWebhookDisabled:
		if !requiredText(data.Organization, data.EndpointName, data.Reason) || !requiredTime(data.DisabledAt) || !ValidURL(data.WebhookURL) {
			return fmt.Errorf("invalid webhook notification data")
		}
	default:
		return fmt.Errorf("unsupported email template")
	}
	return nil
}

func requiredText(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\r\n\x00") {
			return false
		}
	}
	return true
}

func requiredTime(value *time.Time) bool {
	return value != nil && !value.IsZero()
}

// ValidURL accepts HTTPS links and HTTP links to localhost or loopback addresses.
func ValidURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.ContainsAny(value, "\\\\\r\n\t\x00") {
		return false
	}

	if u.Scheme == "https" {
		return true
	}

	if u.Scheme != "http" {
		return false
	}

	if strings.EqualFold(u.Hostname(), "localhost") {
		return true
	}

	address, err := netip.ParseAddr(u.Hostname())
	return err == nil && address.IsLoopback()
}

func validateBilling(name string, data Data) error {
	if !requiredText(data.Organization) || !requiredTime(data.DetectedAt) || !ValidURL(data.ConsoleURL) {
		return fmt.Errorf("invalid billing notice")
	}
	switch name {
	case TemplateLowBalance, TemplateCreditsAdded, TemplateRechargeFailed, TemplateSpendingWarning:
		if data.AmountMicros == nil || *data.AmountMicros < 0 {
			return fmt.Errorf("invalid billing amount")
		}
	}
	switch name {
	case TemplateCreditsAdded:
		if !requiredText(data.Source) || *data.AmountMicros == 0 {
			return fmt.Errorf("invalid credit details")
		}
	case TemplateRechargeFailed:
		if *data.AmountMicros == 0 {
			return fmt.Errorf("missing recharge amount")
		}
	case TemplateSpendingWarning, TemplateSpendingLimit:
		if data.LimitMicros == nil || *data.LimitMicros <= 0 || (data.Period != "Daily" && data.Period != "Monthly") {
			return fmt.Errorf("invalid spending limit")
		}
	case TemplateGracePeriodEnding:
		if !requiredTime(data.GraceEndsAt) || !data.GraceEndsAt.After(*data.DetectedAt) {
			return fmt.Errorf("invalid grace period")
		}
	case TemplatePlanChanged:
		if !requiredText(data.Plan) {
			return fmt.Errorf("missing plan")
		}
	}
	return nil
}
