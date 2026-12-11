package config

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/kegryn/kegryn/server/internal/security/egress"
)

func (c Config) Validate() error {
	_, err := c.SIPEgressPolicy()
	return err
}

func (c Config) ValidateForServer() error {
	return requireSettings(map[string]string{
		"DATABASE_URL":                    c.DatabaseURL,
		"VALKEY_ADDRESS":                  c.ValkeyAddress,
		"TURN_AUTH_SECRET":                c.TURNAuthSecret,
		"BFF_IDENTITY_PUBLIC_KEYS":        c.BFFIdentityPublicKeys,
		"BFF_IDENTITY_ML_DSA_PUBLIC_KEYS": c.BFFIdentityMLDSAPublicKeys,
		"RUSTFS_ACCESS_KEY":               c.RustFSAccessKey,
		"RUSTFS_SECRET_KEY":               c.RustFSSecretKey,
		"RUSTFS_BUCKET":                   c.RustFSBucket,
	})
}

func (c Config) ValidateForWorker() error {
	return requireSettings(map[string]string{
		"DATABASE_URL":      c.DatabaseURL,
		"VALKEY_ADDRESS":    c.ValkeyAddress,
		"NATS_URL":          c.NATSURL,
		"ENCRYPTION_KEY":    c.EncryptionKey,
		"RUSTFS_ACCESS_KEY": c.RustFSAccessKey,
		"RUSTFS_SECRET_KEY": c.RustFSSecretKey,
		"RUSTFS_BUCKET":     c.RustFSBucket,
	})
}

func requireSettings(values map[string]string) error {
	for _, key := range []string{
		"DATABASE_URL",
		"VALKEY_ADDRESS",
		"NATS_URL",
		"ENCRYPTION_KEY",
		"TURN_AUTH_SECRET",
		"BFF_IDENTITY_PUBLIC_KEYS",
		"BFF_IDENTITY_ML_DSA_PUBLIC_KEYS",
		"RUSTFS_ACCESS_KEY",
		"RUSTFS_SECRET_KEY",
		"RUSTFS_BUCKET",
	} {
		if value, ok := values[key]; ok && strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", key)
		}
	}
	return nil
}

func (c Config) TrustedProxyPrefixes() ([]netip.Prefix, error) {
	result := make([]netip.Prefix, 0, len(c.TrustedProxyCIDRs))
	for _, value := range c.TrustedProxyCIDRs {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("parse trusted proxy CIDR %q: %w", value, err)
		}
		result = append(result, prefix.Masked())
	}
	return result, nil
}

func (c Config) SIPEgressPolicy() (egress.Policy, error) {
	policy := egress.Policy{}
	if len(c.SIPAllowedEgressIPs) == 0 {
		return policy, nil
	}
	if c.AppEnv != "acceptance" {
		return policy, fmt.Errorf("SIP_ALLOWED_EGRESS_IPS is restricted to acceptance deployments")
	}
	for _, value := range c.SIPAllowedEgressIPs {
		address, err := netip.ParseAddr(value)
		if err != nil || address.Zone() != "" {
			return egress.Policy{}, fmt.Errorf("invalid SIP_ALLOWED_EGRESS_IPS entry")
		}
		policy.AdditionalAllowedIPs = append(policy.AdditionalAllowedIPs, address.Unmap())
	}
	return policy, nil
}
