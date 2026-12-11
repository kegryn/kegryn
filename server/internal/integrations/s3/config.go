package s3

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kegryn/kegryn/server/internal/security/egress"
)

type Config struct {
	Endpoint     string
	Region       string
	AccessKey    string
	SecretKey    string
	Bucket       string
	ObjectPrefix string
	UsePathStyle bool
}

type Client struct {
	endpoint     *url.URL
	access       string
	secret       string
	bucket       string
	region       string
	objectPrefix string
	usePathStyle bool
	http         *http.Client
	now          func() time.Time
}

var (
	bucketName  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionName  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)
	pathSegment = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	accessKeyID = regexp.MustCompile(`^[a-zA-Z0-9_+=.-]{1,256}$`)
	httpClient  = &http.Client{
		Transport: egress.NewTransport(),
		Timeout:   5 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

func New(config Config) (*Client, error) {
	endpoint, err := url.Parse(config.Endpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" ||
		(endpoint.Path != "" && endpoint.Path != "/") {
		return nil, fmt.Errorf("S3 endpoint must be an HTTPS origin")
	}
	if ip, err := netip.ParseAddr(endpoint.Hostname()); err == nil {
		if !config.UsePathStyle {
			return nil, fmt.Errorf("S3 IP endpoints require path-style addressing")
		}
		if err := egress.ValidateAddress(ip); err != nil {
			return nil, err
		}
	}
	if !regionName.MatchString(config.Region) {
		return nil, fmt.Errorf("invalid S3 region")
	}
	if !bucketName.MatchString(config.Bucket) || strings.Contains(config.Bucket, "..") || net.ParseIP(config.Bucket) != nil {
		return nil, fmt.Errorf("invalid S3 bucket name")
	}
	if !accessKeyID.MatchString(config.AccessKey) || strings.TrimSpace(config.SecretKey) == "" || len(config.SecretKey) > 1024 {
		return nil, fmt.Errorf("invalid S3 credentials")
	}
	if config.ObjectPrefix != "" {
		if len(config.ObjectPrefix) > 256 {
			return nil, fmt.Errorf("S3 object prefix is too long")
		}
		for _, part := range strings.Split(config.ObjectPrefix, "/") {
			if part == "." || part == ".." || !pathSegment.MatchString(part) {
				return nil, fmt.Errorf("invalid S3 object prefix")
			}
		}
	}
	return &Client{
		endpoint: endpoint, region: config.Region, access: config.AccessKey, secret: config.SecretKey,
		bucket: config.Bucket, objectPrefix: config.ObjectPrefix, usePathStyle: config.UsePathStyle,
		http: httpClient, now: time.Now,
	}, nil
}
