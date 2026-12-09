// Package types 定义业务域对外 DTO：请求体、响应体与中间结构。
package types

import "time"

// GroupCreateRequest 是 POST /groups 的请求体。
type GroupCreateRequest struct {
	GroupName        string   `json:"groupName" binding:"required"`
	Notification     string   `json:"notification"`
	Introduction     string   `json:"introduction"`
	FaceURL          string   `json:"faceURL"`
	MemberUserIDs    []string `json:"memberUserIDs"`
	AdminUserIDs     []string `json:"adminUserIDs"`
	GroupType        int32    `json:"groupType"`
	NeedVerification int32    `json:"needVerification"`

	// 业务扩展字段（本地表）。
	BusinessCategory int8   `json:"businessCategory"`
	DeptID           *int64 `json:"deptId"`
	BusinessNote     string `json:"businessNote"`
	JoinApproval     bool   `json:"joinApproval"`
}

// GroupUpdateRequest 是 PATCH /groups/{id} 的请求体（所有字段可选）。
type GroupUpdateRequest struct {
	GroupName        *string `json:"groupName"`
	Notification     *string `json:"notification"`
	Introduction     *string `json:"introduction"`
	FaceURL          *string `json:"faceURL"`
	NeedVerification *int32  `json:"needVerification"`

	// 业务扩展字段更新（本地表）。
	BusinessCategory *int8   `json:"businessCategory"`
	DeptID           *int64  `json:"deptId"`
	BusinessNote     *string `json:"businessNote"`
	JoinApproval     *bool   `json:"joinApproval"`
}

// GroupJoinRequest 是 POST /groups/{id}/join 的请求体。
type GroupJoinRequest struct {
	ReqMessage string `json:"reqMessage"`
}

// GroupInviteRequest 是 POST /groups/{id}/members 的请求体。
type GroupInviteRequest struct {
	InvitedUserIDs []string `json:"invitedUserIDs" binding:"required"`
	Reason         string   `json:"reason"`
}

// GroupKickRequest 是 DELETE /groups/{id}/members/{userId} 的请求体（reason 可选）。
type GroupKickRequest struct {
	Reason string `json:"reason"`
}

// GroupMuteMemberRequest 是 POST /groups/{id}/members/{userId}/mute 的请求体。
type GroupMuteMemberRequest struct {
	// MutedSeconds 禁言时长（秒）。
	MutedSeconds uint32 `json:"mutedSeconds"`
}

// GroupTransferRequest 是 POST /groups/{id}/transfer 的请求体。
type GroupTransferRequest struct {
	NewOwnerUserID string `json:"newOwnerUserID" binding:"required"`
}

// GroupAdminRequest 是 POST /groups/{id}/admins / DELETE /groups/{id}/admins/{userId} 的请求体。
type GroupAdminRequest struct {
	UserIDs []string `json:"userIDs" binding:"required"`
}

// GroupApplicationHandleRequest 是 POST /groups/{id}/applications/{userId} 的请求体。
type GroupApplicationHandleRequest struct {
	Approve   bool   `json:"approve"`
	HandleMsg string `json:"handleMsg"`
}

// GroupView 是群列表/详情的返回项。
type GroupView struct {
	GroupID          string    `json:"groupId"`
	GroupName        string    `json:"groupName"`
	Notification     string    `json:"notification"`
	Introduction     string    `json:"introduction"`
	FaceURL          string    `json:"faceURL"`
	OwnerUserID      string    `json:"ownerUserID"`
	CreateTime       time.Time `json:"createTime"`
	MemberCount      uint32    `json:"memberCount"`
	GroupType        int32     `json:"groupType"`
	NeedVerification int32     `json:"needVerification"`

	// 业务扩展字段（本地表）。
	BusinessCategory int8   `json:"businessCategory"`
	DeptID           *int64 `json:"deptId"`
	BusinessNote     string `json:"businessNote"`
	JoinApproval     bool   `json:"joinApproval"`
}

// GroupListView 是 GET /groups 的分页响应。
type GroupListView struct {
	Total int32       `json:"total"`
	Items []GroupView `json:"items"`
}

// GroupMemberView 是群成员条目。
type GroupMemberView struct {
	UserID      string    `json:"userId"`
	Nickname    string    `json:"nickname"`
	FaceURL     string    `json:"faceURL"`
	RoleLevel   int32     `json:"roleLevel"`
	JoinTime    time.Time `json:"joinTime"`
	JoinSource  int32     `json:"joinSource"`
	MuteEndTime time.Time `json:"muteEndTime"`
}

// GroupMemberListView 是 GET /groups/{id}/members 的分页响应。
type GroupMemberListView struct {
	Total int32             `json:"total"`
	Items []GroupMemberView `json:"items"`
}

// GroupApplicationView 是入群申请条目。
type GroupApplicationView struct {
	UserID        string    `json:"userId"`
	Nickname      string    `json:"nickname"`
	FaceURL       string    `json:"faceURL"`
	ReqMsg        string    `json:"reqMsg"`
	ReqTime       time.Time `json:"reqTime"`
	HandleResult  int32     `json:"handleResult"`
	HandleMsg     string    `json:"handleMsg"`
	HandleTime    time.Time `json:"handleTime"`
	JoinSource    int32     `json:"joinSource"`
	InviterUserID string    `json:"inviterUserID"`
}

// GroupApplicationListView 是 GET /groups/{id}/applications 的分页响应。
type GroupApplicationListView struct {
	Total int32                  `json:"total"`
	Items []GroupApplicationView `json:"items"`
}

// ===== 群文件 =====

// GroupFilePresignRequest 是申请群文件直传 URL 的请求体。
type GroupFilePresignRequest struct {
	FileName string `json:"fileName" binding:"required"`
	MIME     string `json:"mime"`
	Size     int64  `json:"size" binding:"required"`
	SHA256   string `json:"sha256"`
}

// GroupFilePresignResp 是群文件直传申请的响应。
type GroupFilePresignResp struct {
	FileID    string            `json:"fileId"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

// GroupFileUploaderBrief 是群文件上传者的简要资料。
type GroupFileUploaderBrief struct {
	UserID   string `json:"userId"`
	Nickname string `json:"nickname"`
	FaceURL  string `json:"faceURL"`
}

// GroupFileView 是群文件的对外视图。
type GroupFileView struct {
	GroupFileID string                  `json:"groupFileId"`
	FileID      string                  `json:"fileId"`
	FileName    string                  `json:"fileName"`
	Size        int64                   `json:"size"`
	MIME        string                  `json:"mime"`
	Status      int32                   `json:"status"`
	UploaderID  string                  `json:"uploaderId"`
	Uploader    *GroupFileUploaderBrief `json:"uploader,omitempty"`
	CreatedAt   time.Time               `json:"createdAt"`
	// DownloadURL 是下载预签名 URL（仅 GetFile 返回，列表里不返回）。
	DownloadURL string    `json:"downloadUrl,omitempty"`
	URLExpireAt time.Time `json:"urlExpireAt,omitempty"`
}

// GroupFileListView 是群文件列表的响应。
type GroupFileListView struct {
	Page     int32            `json:"page"`
	PageSize int32            `json:"pageSize"`
	Total    int64            `json:"total"`
	Items    []*GroupFileView `json:"items"`
}

// GroupFileCompleteRequest 是完成群文件上传的请求体。
type GroupFileCompleteRequest struct {
	FileID   string `json:"fileId" binding:"required"`
	FileName string `json:"fileName" binding:"required"`
}

// GroupFileMultipartCompleteRequest 是完成群文件分片上传的请求体；
// parts 由客户端逐片 PUT 成功后收集 PartNumber + ETag 上报。
type GroupFileMultipartCompleteRequest struct {
	FileID   string                   `json:"fileId" binding:"required"`
	FileName string                   `json:"fileName" binding:"required"`
	Parts    []MultipartCompletedPart `json:"parts" binding:"required,min=1,max=100,dive"`
}

// GroupFileAbortMultipartRequest 是放弃群文件分片上传的请求体。
type GroupFileAbortMultipartRequest struct {
	FileID string `json:"fileId" binding:"required"`
}
