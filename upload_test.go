package archiver

import (
	"fmt"
	"testing"
)

var testURLExample = `s3://<credentialID>:<credentialSecret>@<awsRegion>/<bucket>/<path>`
var testURL = ``

func TestS3(t *testing.T) {
	if testURL != `` {
		fmt.Print(UploadS3(`README.md`, testURL))
	}
}

func TestParseS3UploadTarget(t *testing.T) {
	tests := []struct {
		name    string
		rawURL  string
		want    s3UploadTarget
		wantErr bool
	}{
		{
			name:   "bucket and key",
			rawURL: `s3://access:secret@us-east-1/archive/backups/file.tar`,
			want: s3UploadTarget{
				region:    `us-east-1`,
				accessKey: `access`,
				secretKey: `secret`,
				bucket:    `archive`,
				key:       `backups/file.tar`,
			},
		},
		{
			name:    "wrong scheme",
			rawURL:  `https://access:secret@us-east-1/archive/file.tar`,
			wantErr: true,
		},
		{
			name:    "missing credentials",
			rawURL:  `s3://us-east-1/archive/file.tar`,
			wantErr: true,
		},
		{
			name:    "missing key",
			rawURL:  `s3://access:secret@us-east-1/archive`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseS3UploadTarget(tt.rawURL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseS3UploadTarget() error = %v, wantErr %t", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("parseS3UploadTarget() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
