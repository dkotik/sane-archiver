package archiver

import (
	"context"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
)

// ErrS3URLError is a generic message indicating that provided S3 URL is improper.
var ErrS3URLError = errors.New(`provided S3 URL does not follow the proper format: s3://<credentialID>:<credentialSecret>@<awsRegion>/<bucket>/<path>`)

type s3UploadTarget struct {
	region    string
	accessKey string
	secretKey string
	bucket    string
	key       string
}

func parseS3UploadTarget(rawURL string) (s3UploadTarget, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return s3UploadTarget{}, err
	}
	if u.Scheme != `s3` || u.User == nil {
		return s3UploadTarget{}, ErrS3URLError
	}
	password, ok := u.User.Password()
	if !ok {
		return s3UploadTarget{}, ErrS3URLError
	}

	bucket, key, ok := strings.Cut(strings.TrimPrefix(u.Path, `/`), `/`)
	if !ok || bucket == `` || key == `` {
		return s3UploadTarget{}, ErrS3URLError
	}

	return s3UploadTarget{
		region:    u.Host,
		accessKey: u.User.Username(),
		secretKey: password,
		bucket:    bucket,
		key:       key,
	}, nil
}

// UploadS3 pushes one file to AWS S3 bucket.
func UploadS3(file string, rawURL string) error {
	if strings.HasSuffix(rawURL, `/`) {
		rawURL += filepath.Base(file)
	}
	target, err := parseS3UploadTarget(rawURL)
	if err != nil {
		return err
	}

	handle, err := os.Open(file)
	if err != nil {
		return err
	}
	defer handle.Close()

	cfg, err := config.LoadDefaultConfig(
		context.Background(),
		config.WithRegion(target.region),
		config.WithCredentialsProvider(aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(target.accessKey, target.secretKey, ``))),
		config.WithRetryer(func() aws.Retryer {
			return retry.AddWithMaxAttempts(retry.NewStandard(), 4)
		}),
	)
	if err != nil {
		return err
	}

	uploader := transfermanager.NewFromConfig(cfg, func(options *transfermanager.Options) {
		options.Concurrency = 5
		options.PartSizeBytes = 5 * 1024 * 1024
		options.MultipartUploadThreshold = 5 * 1024 * 1024
	})
	_, err = uploader.UploadObject(context.Background(), &transfermanager.UploadObjectInput{
		Bucket: aws.String(target.bucket),
		Key:    aws.String(target.key),
		Body:   handle,
	})
	if err == nil {
		log.Printf("[S3] Successfully uploaded %s to %s/%s.", file, target.bucket, target.key)
	} else {
		log.Printf("[S3] There was an error uploading %s to %s/%s: %s.", file, target.bucket, target.key, err.Error())
	}
	return err
}
