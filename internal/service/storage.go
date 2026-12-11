package service

import (
	"context"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
)

type StorageService struct {
	client     *s3.Client
	bucketName string
	publicURL  string
}

func NewStorageService() (*StorageService, error) {
	accountID := os.Getenv("R2_ACCOUNT_ID")
	accessKey := os.Getenv("R2_ACCESS_KEY_ID")
	secretKey := os.Getenv("R2_SECRET_ACCESS_KEY")
	bucketName := os.Getenv("R2_BUCKET_NAME")
	publicURL := os.Getenv("R2_PUBLIC_URL")

	if accountID == "" || accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("R2 credentials are not fully configured")
	}

	// 加载基础配置（凭证 + region）
	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithRegion("auto"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load R2 config: %w", err)
	}

	// 使用 BaseEndpoint 指定 R2 的 S3 API 地址
	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", accountID)
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})

	return &StorageService{
		client:     client,
		bucketName: bucketName,
		publicURL:  publicURL,
	}, nil
}

// UploadAvatar 上传头像并返回公开 URL
func (s *StorageService) UploadAvatar(ctx context.Context, file multipart.File, header *multipart.FileHeader) (string, error) {
	// 1. 限制大小 (2MB)
	if header.Size > 2*1024*1024 {
		return "", fmt.Errorf("图片大小不能超过 2MB")
	}

	// 只允许常见图片格式
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
		return "", fmt.Errorf("只支持 jpg, png, webp 格式")
	}

	// 3. 生成随机 Key (防止重名)
	key := fmt.Sprintf("avatars/%s%s", uuid.New().String(), ext)

	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(key),
		Body:   file,
	})

	if err != nil {
		return "", fmt.Errorf("上传文件失败: %v", err)
	}

	// 5. 返回拼接后的公开访问 URL
	return fmt.Sprintf("%s/%s", strings.TrimSuffix(s.publicURL, "/"), key), nil
}

// DeleteFile 根据完整的 URL 删除 R2 上的旧文件
func (s *StorageService) DeleteFile(ctx context.Context, fileURL string) error {
	if fileURL == "" {
		return nil
	}
	// 简单通过 /avatars/ 截取文件的 key
	parts := strings.Split(fileURL, "/avatars/")
	if len(parts) != 2 {
		return nil
	}
	key := "avatars/" + parts[1]

	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(key),
	})
	return err
}
