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

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/security/egress"
)

type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
}

var (
	bucketName  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	accessKeyID = regexp.MustCompile(`^[a-zA-Z0-9_+=.-]{1,256}$`)
	httpClient  = &http.Client{
		Transport: observability.Transport{
			Service: "s3",
			Base:    egress.NewTransport(),
		},
		Timeout: 5 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

func New(config Config) (*Client, error) {
	return newClient(config, httpClient)
}

func newClient(config Config, transport aws.HTTPClient) (*Client, error) {
	if err := validateConfig(config); err != nil {
		return nil, err
	}

	sdk := awss3.New(awss3.Options{
		BaseEndpoint: aws.String(config.Endpoint),
		Region:       "us-east-1",
		HTTPClient:   transport,
		Credentials: credentials.NewStaticCredentialsProvider(
			config.AccessKey,
			config.SecretKey,
			"",
		),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})

	return &Client{
		sdk:    sdk,
		bucket: config.Bucket,
	}, nil
}

func validateConfig(config Config) error {
	endpoint, err := url.Parse(config.Endpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" ||
		(endpoint.Path != "" && endpoint.Path != "/") {
		return fmt.Errorf("S3 endpoint must be an HTTPS origin")
	}
	if _, err := netip.ParseAddr(endpoint.Hostname()); err == nil {
		return fmt.Errorf("S3 endpoint must use a hostname for virtual-hosted addressing")
	}
	if !bucketName.MatchString(config.Bucket) || strings.Contains(config.Bucket, "..") ||
		net.ParseIP(config.Bucket) != nil {
		return fmt.Errorf("invalid S3 bucket name")
	}
	if !accessKeyID.MatchString(config.AccessKey) || strings.TrimSpace(config.SecretKey) == "" ||
		len(config.SecretKey) > 1024 {
		return fmt.Errorf("invalid S3 credentials")
	}

	return nil
}
