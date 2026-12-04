package config

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/leamout/leamout/server/internal/security/egress"
)

func (c Config) Validate() error {
	_, err := c.SIPEgressPolicy()
	return err
}

func (c Config) ValidateForServer() error {
	return requireSettings(map[string]string{
		"DATABASE_URL":            c.DatabaseURL,
		"VALKEY_ADDRESS":          c.ValkeyAddress,
		"ENCRYPTION_KEY":          c.EncryptionKey,
		"RUSTFS_ACCESS_KEY":       c.RustFSAccessKey,
		"RUSTFS_SECRET_KEY":       c.RustFSSecretKey,
		"RUSTFS_BUCKET":           c.RustFSBucket,
		"RUSTFS_ACCESS_KEY":       c.RustFSAccessKey,
		"RUSTFS_SECRET_KEY":       c.RustFSSecretKey,
		"RUSTFS_BUCKET":           c.RustFSBucket,
		"TURN_AUTH_SECRET":        c.TURNAuthSecret,
		"KINDE_CLIENT_SECRET":     c.Kinde.ClientSecret,
		"RUSTFS_ACCESS_KEY":       c.RustFSAccessKey,
		"RUSTFS_SECRET_KEY":       c.RustFSSecretKey,
		"RUSTFS_BUCKET":           c.RustFSBucket,
		"RUSTFS_ACCESS_KEY":       c.RustFSAccessKey,
		"RUSTFS_SECRET_KEY":       c.RustFSSecretKey,
		"RUSTFS_BUCKET":           c.RustFSBucket,
	})
}

func (c Config) ValidateForWorker() error {
	return requireSettings(map[string]string{
		"DATABASE_URL":            c.DatabaseURL,
		"VALKEY_ADDRESS":          c.ValkeyAddress,
		"NATS_URL":                c.NATSURL,
		"MEDIA_CONTROL_TOKEN":     c.MediaControlToken,
		"ENCRYPTION_KEY":          c.EncryptionKey,
	})
}

func requireSettings(values map[string]string) error {
	for _, key := range []string{
		"DATABASE_URL",
		"VALKEY_ADDRESS",
		"NATS_URL",
		"MEDIA_CONTROL_TOKEN",
		"ENCRYPTION_KEY",
		"TURN_AUTH_SECRET",
		"KINDE_CLIENT_SECRET",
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
