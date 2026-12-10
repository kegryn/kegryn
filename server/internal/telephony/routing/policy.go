package routing

// DefaultPolicy validates inbound route tuples resolved by the deployment SIP router.
type DefaultPolicy struct{}

func (DefaultPolicy) ValidateInbound(req InboundRequest) error {
	return validateInboundRequest(req)
}
