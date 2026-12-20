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
	Endpoint     string
	Region       string
	AccessKey    string
	SecretKey    string
	Bucket       string
	ObjectPrefix string
	KMSKeyID     string
	UsePathStyle bool
}

var (
	bucketName  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionName  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)
	pathSegment = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	accessKeyID = regexp.MustCompile(`^[a-zA-Z0-9_+=.-]{1,256}$`)
	httpClient  = &http.Client{
		Transport: observability.Transport{Service: "s3", Base: egress.NewTransport()},
		Timeout:   5 * time.Minute,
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
		BaseEndpoint:               aws.String(config.Endpoint),
		Region:                     config.Region,
		UsePathStyle:               config.UsePathStyle,
		HTTPClient:                 transport,
		Credentials:                credentials.NewStaticCredentialsProvider(config.AccessKey, config.SecretKey, ""),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})

	return &Client{
		sdk:          sdk,
		kmsKeyID:     config.KMSKeyID,
		bucket:       config.Bucket,
		objectPrefix: config.ObjectPrefix,
	}, nil
}

var kmsKeyARN = regexp.MustCompile(
	`^arn:aws(-cn|-us-gov)?:kms:([a-z0-9-]+):[0-9]{12}:key/([a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}|mrk-[a-f0-9]{32})$`,
)

func validateConfig(config Config) error {
	if config.KMSKeyID != "" {
		matches := kmsKeyARN.FindStringSubmatch(config.KMSKeyID)
		if matches == nil || matches[2] != config.Region {
			return fmt.Errorf("kms_key_id must be a KMS key ARN in the bucket region")
		}
	}
	endpoint, err := url.Parse(config.Endpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" ||
		(endpoint.Path != "" && endpoint.Path != "/") {
		return fmt.Errorf("S3 endpoint must be an HTTPS origin")
	}
	if ip, err := netip.ParseAddr(endpoint.Hostname()); err == nil {
		if !config.UsePathStyle {
			return fmt.Errorf("S3 IP endpoints require path-style addressing")
		}
		if err := egress.ValidateAddress(ip); err != nil {
			return err
		}
	}
	if !regionName.MatchString(config.Region) {
		return fmt.Errorf("invalid S3 region")
	}
	if !bucketName.MatchString(config.Bucket) || strings.Contains(config.Bucket, "..") || net.ParseIP(config.Bucket) != nil {
		return fmt.Errorf("invalid S3 bucket name")
	}
	if !accessKeyID.MatchString(config.AccessKey) || strings.TrimSpace(config.SecretKey) == "" || len(config.SecretKey) > 1024 {
		return fmt.Errorf("invalid S3 credentials")
	}
	if config.ObjectPrefix != "" {
		if len(config.ObjectPrefix) > 256 {
			return fmt.Errorf("S3 object prefix is too long")
		}
		for _, part := range strings.Split(config.ObjectPrefix, "/") {
			if part == "." || part == ".." || !pathSegment.MatchString(part) {
				return fmt.Errorf("invalid S3 object prefix")
			}
		}
	}
	return nil
}
