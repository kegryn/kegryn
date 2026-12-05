package rustfs

import (
    "fmt"
    "net/url"
    "strings"
    "net/http"
    "time"
)

const region = "us-east-1"

type Config struct {
    Endpoint  string
    AccessKey string
    SecretKey string
    Bucket    string
}

type Client struct {
    endpoint *url.URL
    access   string
    secret   string
    bucket   string
    http     *http.Client
    now      func() time.Time
}

func New(config Config) (*Client, error) {
    endpoint, err := url.Parse(strings.TrimRight(strings.TrimSpace(config.Endpoint), "/"))
    if err != nil || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" ||
        (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
        return nil, fmt.Errorf("RustFS endpoint must be an absolute HTTP(S) URL")
    }
    if strings.TrimSpace(config.AccessKey) == "" || strings.TrimSpace(config.SecretKey) == "" {
        return nil, fmt.Errorf("RustFS access and secret keys are required")
    }
    if strings.TrimSpace(config.Bucket) == "" {
        return nil, fmt.Errorf("RustFS bucket is required")
    }

    return &Client{
        endpoint: endpoint,
        access: strings.TrimSpace(config.AccessKey),
        secret: strings.TrimSpace(config.SecretKey),
        bucket: strings.TrimSpace(config.Bucket),
        http: &http.Client{},
        now: time.Now,
    }, nil
}
