package plans

// Feature identifies a commercial capability independently of Paddle.
type Feature string

const (
	FeatureBYOCSIP                     Feature = "byocsip"
	FeatureKYOK                        Feature = "kyok"
	FeatureCallBoundIdentity           Feature = "call_bound_identity"
	FeaturePIIRedaction                Feature = "piiredaction"
	FeatureAutoRecharge                Feature = "auto_recharge"
	FeatureDedicatedInfrastructure     Feature = "dedicated_infrastructure"
	FeaturePrivateNetworking           Feature = "private_networking"
	FeatureSSO                         Feature = "sso"
	FeatureBYOSAudio                   Feature = "byosaudio"
	FeatureCustomerManagedKMS          Feature = "customer_managed_kms"
	FeatureMultiTrunkFailover          Feature = "multi_trunk_failover"
	FeatureCustomAuthorizationPolicies Feature = "custom_authorization_policies"
	FeatureAdvancedAuditGovernance     Feature = "advanced_audit_governance"
	FeatureTraceExport                 Feature = "trace_export"
)

// Allows denies unknown capabilities and unresolved contract defaults.
func (p Plan) Allows(feature Feature) bool {
	if p.CustomTerms {
		return false
	}
	switch feature {
	case FeatureBYOCSIP:
		return p.BYOCSIP
	case FeatureKYOK:
		return p.KYOK
	case FeatureCallBoundIdentity:
		return p.CallBoundIdentity
	case FeaturePIIRedaction:
		return p.PIIRedaction
	case FeatureAutoRecharge:
		return p.AutoRecharge
	case FeatureDedicatedInfrastructure:
		return p.DedicatedInfrastructure
	case FeaturePrivateNetworking:
		return p.PrivateNetworking
	case FeatureSSO:
		return p.SSO
	case FeatureBYOSAudio:
		return p.BYOSAudio
	case FeatureCustomerManagedKMS:
		return p.CustomerManagedKMS
	case FeatureMultiTrunkFailover:
		return p.MultiTrunkFailover
	case FeatureCustomAuthorizationPolicies:
		return p.CustomAuthorizationPolicies
	case FeatureAdvancedAuditGovernance:
		return p.AdvancedAuditGovernance
	case FeatureTraceExport:
		return p.TraceExport
	default:
		return false
	}
}
