package s3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type Object struct {
	Body          io.ReadCloser
	ContentType   string
	ContentLength *int64
}

func (c *Client) PutObject(
	ctx context.Context,
	key string,
	contentType string,
	body io.ReadSeeker,
	size int64,
) error {
	return c.put(ctx, key, contentType, body, size, false)
}

func (c *Client) PutRecording(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	return c.put(ctx, key, "audio/wav", body, size, true)
}

func (c *Client) put(
	ctx context.Context,
	key, contentType string,
	body io.ReadSeeker,
	size int64,
	exclusive bool,
) error {
	objectKey, err := c.objectKey(key)
	if err != nil {
		return err
	}
	if body == nil || size <= 0 {
		return fmt.Errorf("S3 object body and positive size are required")
	}

	input := &awss3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(objectKey),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
		Body:          body,
	}
	if c.kmsKeyID != "" {
		input.ServerSideEncryption = types.ServerSideEncryptionAwsKms
		input.SSEKMSKeyId = aws.String(c.kmsKeyID)
	}
	if exclusive {
		input.IfNoneMatch = aws.String("*")
	}
	_, err = c.sdk.PutObject(ctx, input)
	var api smithy.APIError
	if exclusive && errors.As(err, &api) && api.ErrorCode() == "PreconditionFailed" {
		// The previous PUT may have succeeded before its acknowledgement was lost.
		existing, getErr := c.GetObject(ctx, key)
		if getErr != nil {
			return getErr
		}
		defer existing.Body.Close()
		if _, err = body.Seek(0, io.SeekStart); err != nil {
			return err
		}
		local, remote := sha256.New(), sha256.New()
		if _, err = io.Copy(local, body); err != nil {
			return err
		}
		if _, err = io.Copy(remote, io.LimitReader(existing.Body, size+1)); err != nil {
			return err
		}
		if !bytes.Equal(local.Sum(nil), remote.Sum(nil)) {
			return errors.New("recording object conflict")
		}
		return nil
	}
	if err != nil {
		return operationError(ctx, "put S3 object", err)
	}
	return nil
}

func (c *Client) DeleteObject(ctx context.Context, key string) error {
	objectKey, err := c.objectKey(key)
	if err != nil {
		return err
	}
	_, err = c.sdk.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return operationError(ctx, "delete S3 object", err)
	}
	return nil
}

func (c *Client) GetObject(ctx context.Context, key string) (*Object, error) {
	objectKey, err := c.objectKey(key)
	if err != nil {
		return nil, err
	}
	out, err := c.sdk.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return nil, operationError(ctx, "get S3 object", err)
	}
	return &Object{
		Body:          out.Body,
		ContentType:   aws.ToString(out.ContentType),
		ContentLength: out.ContentLength,
	}, nil
}
