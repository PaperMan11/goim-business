package file_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"goim-business/internal/domain/file"
)

// 群文件小文件走单文件 PUT：不超过 8MB 的申请可通过。
func TestValidateUploadGroupFileWithinSingleLimit(t *testing.T) {
	require.NoError(t, file.ValidateUpload(file.PurposeGroupFile, "text/plain", 1, ""))
	require.NoError(t, file.ValidateUpload(file.PurposeGroupFile, "text/plain", file.MultipartPartSize, ""))
}

// 群文件超过 8MB 时必须改走分片接口。
func TestValidateUploadGroupFileOverSingleLimitRequiresMultipart(t *testing.T) {
	require.ErrorIs(t, file.ValidateUpload(file.PurposeGroupFile, "text/plain", file.MultipartPartSize+1, ""), file.ErrUseMultipart)
}

// 单文件 PUT 仍需守住大小与 MIME 边界。
func TestValidateUploadGroupFileSizeAndMIMEBounds(t *testing.T) {
	require.ErrorIs(t, file.ValidateUpload(file.PurposeGroupFile, "text/plain", 0, ""), file.ErrInvalidSize)
	require.ErrorIs(t, file.ValidateUpload(file.PurposeGroupFile, "text/plain", file.MaxChatFileBytes+1, ""), file.ErrInvalidSize)
	require.ErrorIs(t, file.ValidateUpload(file.PurposeGroupFile, "application/x-msdownload", 1, ""), file.ErrInvalidMIME)
}

// 群文件分片只接受超过单文件上限且不超过 200MB 的文件。
func TestValidateMultipartUploadGroupFileSizeBounds(t *testing.T) {
	require.NoError(t, file.ValidateMultipartUpload(file.PurposeGroupFile, "text/plain", file.MultipartPartSize+1, ""))
	require.NoError(t, file.ValidateMultipartUpload(file.PurposeGroupFile, "text/plain", file.MaxChatFileBytes, ""))

	require.ErrorIs(t, file.ValidateMultipartUpload(file.PurposeGroupFile, "text/plain", 0, ""), file.ErrInvalidSize)
	require.ErrorIs(t, file.ValidateMultipartUpload(file.PurposeGroupFile, "text/plain", -1, ""), file.ErrInvalidSize)
	require.ErrorIs(t, file.ValidateMultipartUpload(file.PurposeGroupFile, "text/plain", file.MultipartPartSize, ""), file.ErrInvalidSize)
	require.ErrorIs(t, file.ValidateMultipartUpload(file.PurposeGroupFile, "text/plain", file.MaxChatFileBytes+1, ""), file.ErrInvalidSize)
}

// 其他用途保持原约束：只有超过单文件上限才允许分片。
func TestValidateMultipartUploadNonGroupRequiresAboveSingleLimit(t *testing.T) {
	require.ErrorIs(t, file.ValidateMultipartUpload(file.PurposeAttachment, "application/pdf", file.MultipartPartSize, ""), file.ErrInvalidSize)
	require.NoError(t, file.ValidateMultipartUpload(file.PurposeAttachment, "application/pdf", file.MultipartPartSize+1, ""))
	require.ErrorIs(t, file.ValidateMultipartUpload(file.PurposeChatImage, "image/png", file.MultipartPartSize+1, ""), file.ErrInvalidPurpose)
}
