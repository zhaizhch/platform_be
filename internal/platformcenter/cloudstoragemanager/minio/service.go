// Package minio service API related handlers
package minio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/domain"

	"github.com/minio/madmin-go/v3"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"go.uber.org/zap"
)

// DefaultQuota 网盘默认配额
const DefaultQuota uint64 = 1024 * 1024 * 1024 * 5 // 5G

// Service contains the values used to contact to minio service
type Service struct {
	apiEndpoint,
	consoleEndpoint,
	root, passwd string
	minioCli *minio.Client
	adminCli *madmin.AdminClient
}

// New return a *Service
func New(apiEndpoint, consoleEndpoint, root, passwd string) *Service {
	return &Service{apiEndpoint: apiEndpoint, consoleEndpoint: consoleEndpoint, root: root, passwd: passwd}
}

// CreateUser set user in minio service
func (t *Service) CreateUser(user, passwd string) (err error) {
	minioNewReq := &minio.Options{Creds: credentials.NewStaticV4(t.root, t.passwd, "")}
	if t.minioCli, err = minio.New(t.apiEndpoint, minioNewReq); err != nil {
		zap.S().Errorf("minio.New: [%s], %v", t.apiEndpoint, err)
		return err
	}

	adminOptions := &madmin.Options{Creds: credentials.NewStaticV4(t.root, t.passwd, "")}
	if t.adminCli, err = madmin.NewWithOptions(t.apiEndpoint, adminOptions); err != nil {
		zap.S().Errorf("madmin.NewWithOptions: [%s], %v", t.apiEndpoint, err)
		return err
	}

	if exists, err := t.minioCli.BucketExists(context.Background(), user); err != nil {
		zap.S().Errorf("minio.BucketExists: [%s]bucketname:[%s], %v", t.apiEndpoint, user, err)
		return err
	} else if !exists {
		if err := t.minioCli.MakeBucket(context.Background(), user, minio.MakeBucketOptions{}); err != nil {
			zap.S().Errorf("minio.MakeBucket: [%s]bucketname:[%s], %v", t.apiEndpoint, user, err)
			return err
		}
	}

	if err := t.adminCli.SetBucketQuota(context.Background(), user, &madmin.BucketQuota{Size: DefaultQuota, Type: madmin.HardQuota}); err != nil {
		zap.S().Errorf("minio.SetBucketQuota: [%s]bucketname:[%s], %v", t.apiEndpoint, user, err)
		return err
	}

	if _, err := t.adminCli.InfoCannedPolicyV2(context.Background(), user); err != nil {
		if err := t.adminCli.AddCannedPolicy(context.Background(), user, []byte(getUserPolicy(user))); err != nil {
			zap.S().Errorf("minio.AddCannedPolicy: [%s]policy:[%s], %v", t.apiEndpoint, user, err)
			return err
		}
	}

	if err := t.adminCli.SetUser(context.Background(), user, passwd, madmin.AccountEnabled); err != nil {
		zap.S().Errorf("minio.SetUser: [%s]user:[%s], %v", t.apiEndpoint, user, err)
		return err
	}

	uinfo, err := t.adminCli.GetUserInfo(context.Background(), user)
	if err != nil {
		zap.S().Errorf("minio.GetUserInfo: [%s]user:[%s], %v", t.apiEndpoint, user, err)
		return err
	}

	if uinfo.PolicyName != user {
		_, err = t.adminCli.AttachPolicy(
			context.Background(),
			madmin.PolicyAssociationReq{Policies: []string{user}, User: user},
		)
		if err != nil {
			zap.S().Errorf("minio.AttachPolicy: [%s]user:[%s], %v", t.apiEndpoint, user, err)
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
func (t *Service) IsOffline() (offline bool, err error) {
	t.minioCli, err = minio.New(t.apiEndpoint, &minio.Options{
		Creds: credentials.NewStaticV4(t.root, t.passwd, ""),
	})
	if err != nil {
		return true, fmt.Errorf("NewStaticV4: [%s] %w", t.apiEndpoint, err)
	}

	return t.minioCli.IsOffline(), nil
}

// CreateAccessKey create temporary credentials of Minio Server API
func (t *Service) CreateAccessKey(user, passwd string) (madmin.Credentials, error) {
	adminCli, err := madmin.NewWithOptions(t.apiEndpoint, &madmin.Options{
		Creds:     credentials.NewStaticV4(user, passwd, ""),
		Secure:    false,
		Transport: nil,
	})
	if err != nil {
		zap.S().Errorf("madmin.NewWithOptions in CreateAccessKey: [%s], %v", t.apiEndpoint, err)
		return madmin.Credentials{}, err
	}

	expiry := time.Now().Add(1 * time.Hour)
	cre, err := adminCli.AddServiceAccount(context.Background(), madmin.AddServiceAccountReq{Expiration: &expiry})
	if err != nil {
		zap.S().Errorf("madmin.AddServiceAccount in CreateAccessKey: [%s], %v", t.apiEndpoint, err)
		return madmin.Credentials{}, err
	}

	return cre, nil
}

// GetLoginCookie get minio console login cookie
func (t *Service) GetLoginCookie(user, passwd string) (string, error) {
	reqMap := map[string]string{"accessKey": user, "secretKey": passwd}
	bodyBytes, _ := json.Marshal(reqMap)

	consoleLoginURL := fmt.Sprintf("http://%s/api/v1/login", t.consoleEndpoint)
	req, err := http.NewRequestWithContext(context.Background(), "POST", consoleLoginURL, bytes.NewBuffer(bodyBytes))
	if err != nil {
		zap.S().Errorf("GetLoginCookie warning: failed to create new request: %v", err)
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	server := &http.Client{Transport: &http.Transport{}}
	resp, err := server.Do(req)
	if err != nil {
		return "", fmt.Errorf("http post to consoleLoginURL: [%s], %w", consoleLoginURL, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			zap.S().Errorf("warning: failed to close response body: %v", err)
		}
	}()

	if resp.StatusCode != http.StatusNoContent {
		respbody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf(
			"http get to consoleLoginURL: [%s], set-cookie is empty, statusCode %v, body [%s]",
			consoleLoginURL, resp.StatusCode, string(respbody))
	}

	cookie := resp.Header.Get("set-cookie")
	if cookie == "" {
		return "", fmt.Errorf(
			"http get to consoleLoginUrl: [%s], set-cookie is empty, statusCode %v",
			consoleLoginURL, resp.StatusCode)
	}

	originCookie, err := http.ParseSetCookie(cookie)
	if err != nil {
		return "", fmt.Errorf("invalid cookie from minio:[%s] err[%w]", cookie, err)
	}

	return (&http.Cookie{
		Name:     originCookie.Name,
		Value:    originCookie.Value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteNoneMode,
	}).String(), nil
}

type bucketsResp struct {
	Buckets []BucketInfo `json:"buckets"`
}

// BucketInfo bucket info from console api
type BucketInfo struct {
	CreationDate time.Time `json:"creation_date"`
	Name         string    `json:"name"`
	Objects      uint64    `json:"objects"`
	Size         uint64    `json:"size"`
}

// GetBucketUsageInfo 根据console的api/v1/buckets接口获取所有桶数据
func (t *Service) GetBucketUsageInfo() (map[string]BucketInfo, error) {
	cookieStr, err := t.GetLoginCookie(t.root, t.passwd)
	if err != nil {
		return nil, err
	}

	bucketsURL := fmt.Sprintf("http://%s/api/v1/buckets", t.consoleEndpoint)
	req, err := http.NewRequestWithContext(context.Background(), "GET", bucketsURL, bytes.NewBuffer(nil))
	if err != nil {
		zap.S().Errorf("get buckets warning: failed to create new request: %v", err)
		return nil, err
	}
	req.Header.Set("cookie", cookieStr)

	server := &http.Client{Transport: &http.Transport{}}
	resp, err := server.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http post to consoleLoginURL: [%s], %w", bucketsURL, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			zap.S().Errorf("warning: failed to close response body: %v", err)
		}
	}()

	buf, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse response body: [%s], %w", bucketsURL, err)
	}
	zap.S().Info("buckets_list", string(buf))

	var response bucketsResp
	if err = json.Unmarshal(buf, &response); err != nil {
		return nil, fmt.Errorf("parse response body: [%s], %w", bucketsURL, err)
	}

	bucket2Info := make(map[string]BucketInfo, len(response.Buckets))
	for _, bucket := range response.Buckets {
		bucket2Info[bucket.Name] = bucket
	}

	return bucket2Info, nil
}

// GetBucketUsageInfoByUserList 根据domain.UserRepo中bucketName逐个计算桶的已用大小和object count
func (t *Service) GetBucketUsageInfoByUserList(
	ctx context.Context,
	list []*domain.UserRepo,
) (*madmin.DataUsageInfo, error) {
	if t.minioCli == nil {
		var err error
		t.minioCli, err = minio.New(t.apiEndpoint, &minio.Options{
			Creds: credentials.NewStaticV4(t.root, t.passwd, ""),
		})
		if err != nil {
			return nil, fmt.Errorf("NewStaticV4: [%s] %w", t.apiEndpoint, err)
		}
	}

	usageInfo := &madmin.DataUsageInfo{BucketsUsage: make(map[string]madmin.BucketUsageInfo, len(list))}
	for _, userRepo := range list {
		bucket := userRepo.DbUser.Bucketname
		objectCh := t.minioCli.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true})
		for obj := range objectCh {
			if obj.Err != nil {
				log.Fatalf("error listing object: %v", obj.Err)
			}

			u := usageInfo.BucketsUsage[bucket]
			u.ObjectsCount++
			if obj.Size > 0 {
				u.Size += uint64(obj.Size)
			}
			usageInfo.BucketsUsage[bucket] = u
		}
	}
	return usageInfo, nil
}
