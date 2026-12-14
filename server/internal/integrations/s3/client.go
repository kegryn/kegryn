package s3

import (
	"context"
	"errors"
	"fmt"
	"strings"

	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type Client struct {
	sdk          *awss3.Client
	kmsKeyID     string
	bucket       string
	objectPrefix string
}

func (c *Client) objectKey(key string) (string, error) {
	for _, segment := range strings.Split(key, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.Contains(segment, "\\") {
			return "", fmt.Errorf("S3 object key is invalid")
		}
	}
	if c.objectPrefix != "" {
		return c.objectPrefix + "/" + key, nil
	}
	return key, nil
}

func operationError(ctx context.Context, operation string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var response *smithyhttp.ResponseError
	if errors.As(err, &response) {
		return fmt.Errorf("%s returned HTTP %d", operation, response.HTTPStatusCode())
	}
	// Provider-controlled error messages can contain request data.
	return fmt.Errorf("%s request failed", operation)
}
