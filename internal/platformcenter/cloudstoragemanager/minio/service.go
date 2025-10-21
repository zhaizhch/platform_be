// Package minio service API related handlers
package minio

import (
	"context"
	"fmt"
	"strings"

	"github.com/minio/madmin-go/v3"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"go.uber.org/zap"
)

// DefaultQuota 网盘默认配额
var DefaultQuota uint64 = 1024 * 1024 * 1024 * 5 // 5G

// Service contains the values used to contact to minio service
type Service struct {
	endpoint, root, passwd string
	minioCli               *minio.Client
	adminCli               *madmin.AdminClient
	credVal                credentials.Value
}

// New return a *Service
func New(endpoint, root, passwd string) *Service {
	return &Service{endpoint: endpoint, root: root, passwd: passwd}
}

// GetMinioCredential 获取minio服务授权，
// endpoint服务地址eg：127.0.0.1:9000，user用户名，passwd用户密码
func (t *Service) GetMinioCredential(user, passwd string) (credentials.Value, error) {
	stsCreOption := credentials.STSAssumeRoleOptions{AccessKey: user, SecretKey: passwd}
	cre, err := credentials.NewSTSAssumeRole("http://"+t.endpoint, stsCreOption)
	if err != nil {
		return credentials.Value{}, fmt.Errorf("NewSTSAssumeRole: %w", err)
	}

	t.minioCli, err = minio.New(t.endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(user, passwd, ""),
	})
	if err != nil {
		return credentials.Value{}, fmt.Errorf("NewStaticV4: %w", err)
	}

	t.credVal, err = cre.GetWithContext(t.minioCli.CredContext())
	if err != nil {
		err = fmt.Errorf("GetWithContext: %w", err)
	}
	return t.credVal, err
}

// CreateUser set user in minio service
func (t *Service) CreateUser(user, passwd string) error {
	_, err := t.GetMinioCredential(t.root, t.passwd)
	if err != nil {
		return err
	}

	creds := credentials.NewStaticV4(t.credVal.AccessKeyID, t.credVal.SecretAccessKey, t.credVal.SessionToken)
	if t.adminCli, err = madmin.NewWithOptions(t.endpoint, &madmin.Options{Creds: creds}); err != nil {
		zap.S().Errorf("minio.NewWithOptions: [%s], %v", t.endpoint, err)
		return err
	}

	if exists, err := t.minioCli.BucketExists(context.Background(), user); err != nil {
		zap.S().Errorf("minio.BucketExists: [%s]bucketname:[%s], %v", t.endpoint, user, err)
		return err
	} else if !exists {
		if err := t.minioCli.MakeBucket(context.Background(), user, minio.MakeBucketOptions{}); err != nil {
			zap.S().Errorf("minio.MakeBucket: [%s]bucketname:[%s], %v", t.endpoint, user, err)
			return err
		}
	}

	if err := t.adminCli.SetBucketQuota(context.Background(), user, &madmin.BucketQuota{Size: DefaultQuota, Type: madmin.HardQuota}); err != nil {
		zap.S().Errorf("minio.SetBucketQuota: [%s]bucketname:[%s], %v", t.endpoint, user, err)
		return err
	}

	if _, err := t.adminCli.InfoCannedPolicy(context.Background(), user); err != nil {
		if err := t.adminCli.AddCannedPolicy(context.Background(), user, []byte(getUserPolicy(user))); err != nil {
			zap.S().Errorf("minio.AddCannedPolicy: [%s]policy:[%s], %v", t.endpoint, user, err)
			return err
		}
	}

	if err := t.adminCli.SetUser(context.Background(), user, passwd, madmin.AccountEnabled); err != nil {
		zap.S().Errorf("minio.SetUser: [%s]user:[%s], %v", t.endpoint, user, err)
		return err
	}

	uinfo, err := t.adminCli.GetUserInfo(context.Background(), user)
	if err != nil {
		zap.S().Errorf("minio.GetUserInfo: [%s]user:[%s], %v", t.endpoint, user, err)
		return err
	}

	if uinfo.PolicyName != user {
		_, err = t.adminCli.AttachPolicy(
			context.Background(),
			madmin.PolicyAssociationReq{Policies: []string{user}, User: user},
		)
		if err != nil {
			zap.S().Errorf("minio.AttachPolicy: [%s]user:[%s], %v", t.endpoint, user, err)
		}
	}

	return err
}

func getUserPolicy(user string) string {
	policy := `{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Effect": "Allow",
            "Action": [
                "s3:GetBucketLocation",
                "s3:ListBucket"
            ],
            "Resource": [
                "arn:aws:s3:::$USERID"
            ]
        },
        {
            "Effect": "Allow",
            "Action": [
                "s3:GetObject",
                "s3:ListBucketMultipartUploads",
                "s3:PutObject",
                "s3:AbortMultipartUpload",
                "s3:DeleteObject"
            ],
            "Resource": [
                "arn:aws:s3:::$USERID/*"
            ]
        }
    ]
}`
	return strings.ReplaceAll(policy, "$USERID", user)
}

// IsOffline is minio service offline
func (t *Service) IsOffline() (bool, error) {
	_, err := t.GetMinioCredential(t.root, t.passwd)
	if err != nil {
		return false, err
	}

	return t.minioCli.IsOffline(), nil
}
