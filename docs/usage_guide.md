# 使用指南

本文档只介绍 `intranet-sdk` 的通用使用方式，不展开某个具体服务的细节。

## 安装

```bash
go get github.com/hujia-team/intranet-sdk
```

## 初始化

推荐使用 STS 凭证初始化：

```go
import intranet "github.com/hujia-team/intranet-sdk"

sdk, err := intranet.NewClient(
	intranet.WithBaseURL("https://intranet.minieye.tech/sys-api"),
	intranet.WithAccessKeyID("your_access_key_id"),
	intranet.WithAccessKeySecret("your_access_key_secret"),
)
if err != nil {
	panic(err)
}
```

可用配置项：

- `WithBaseURL`
- `WithAPIKey`
- `WithUserAgent`
- `WithAccessKeyID`
- `WithAccessKeySecret`

## 服务入口

客户端当前暴露这些服务：

- `sdk.User`
- `sdk.Connector`
- `sdk.ApiKey`
- `sdk.Artifact`
- `sdk.ClawSkill`
- `sdk.Image`

使用制品查询、下载、标签或 changelog 能力时，建议先看
`sdk.Artifact` 接口和 `models` 类型定义，再让 AI 按签名生成脚本。

## 最小示例

```go
userInfo, err := sdk.User.GetUserInfo()
if err != nil {
	return err
}

if userInfo.Username != nil {
	fmt.Printf("username: %s\n", *userInfo.Username)
}
```

## OCI 镜像查询

通过 `sdk.Image.ListImages` 查询 OCI 镜像元数据。请求参数会编码为
`GET /api/v1/images` 的 URL query；传入 `nil` 时使用服务端默认分页。

支持的查询字段包括 `page_num`、`page_size`、`git_repo`、`git_branch`、
`img_fullname`、`digest`、`git_commit_short_hash`、`pipeline_id` 和 `job_id`。

```go
images, err := sdk.Image.ListImages(&models.ImageListReq{
	PageNum:  &pageNum,
	PageSize: &pageSize,
	GitRepo:  &gitRepo,
})
if err != nil {
	return err
}
fmt.Printf("image total: %d\n", images.Total)
```

### img_fullname 支持按片段匹配

`img_fullname` 支持完整写法和片段写法，SDK 原样透传（包括名称中间的空格），
不需要升级 SDK。

匹配规则只有一句话：镜像名称从左到右依次包含输入的所有片段，就算匹配，
没写到的部分自动跳过。片段之间用空格或斜杠分隔都可以；tag 也可以按平时的
习惯用冒号接在名称后面。名称写全时先精确匹配，结果和以前一致；没写全时按
片段匹配，片段不区分大小写。

```go
// 只记得 tag 的开头：名称写全，tag 只写一部分
fullname := "devops muster-frontend v1.4.0-dev"

images, err := sdk.Image.ListImages(&models.ImageListReq{ImgFullname: &fullname})
if err != nil {
	return err
}
```

几种典型写法（例子来自 2026-12-16 的生产数据）：

- 记不清 repository 全称：`devops muster` 返回 muster 开头的四个仓库下的镜像。
- 多级 repository 只记得一部分：`devops backend v0.4.0-20261212` 或只写 `backend`，
  返回 `devops/dev-loop/backend` 下的镜像。
- 不想写 registry：`devops/muster-frontend`、`devops muster-frontend`，
  结果和写全 registry 一样。
- 名称写全了只返回这个名称的镜像：`test-docker trainer` 只返回 trainer 下的；
  要连带名字前缀相同的 trainer-fork-2，写 `test-docker train`。
- 只写 tag：`dev-d0c56a6e`；写成冒号开头的 `:v1.0.63` 是同一个意思，
  都只在 tag 里找。名称里能找到的片段不去 tag 里找，`test` 只返回
  test-docker 下的镜像。

用冒号写 tag 时先精确匹配；tag 精确命中不到会接着按片段匹配：tag 只是大小写
不同（`docker.minieye.tech/devops/infra-guard-api:LATEST` 能查到 tag 是
`latest` 的镜像），或者只是现有 tag 的前缀（`…:mr-8` 能查到所有 tag 以
`mr-8` 开头的镜像），都返回 200 和相近 tag 的镜像。改动之前只要 tag 不完全
相同就返回 404。

不带冒号 tag、不带校验码的写法（含片段写法）是范围筛选，查不到返回 200 和
空列表；用冒号写 tag 或带校验码是定位选择器，按片段也匹配不到才是 404。
因此「查不到」不再等于「不存在」：需要精确判断一个 tag 或仓库是否存在时，
写全名称并比较返回条目的 `img_registry`、`img_project`、`img_repo`、
`img_tag` 是否与输入完全相等（精确匹配区分大小写），或改用带校验码的查询。
片段太短（一两个字母）或只写 tag 时命中的镜像会很多，建议多写几位或把
project 一起写上。

## OCI 镜像差异对比

通过 `sdk.Image.CompareImages` 对比两个 OCI 镜像，获取两镜像对应提交
之间的 commit 差异。请求参数会编码为 `GET /api/v1/image/diff` 的
URL query。

`img_fullname_a` 和 `img_fullname_b` 为必填；`page_num` 和
`page_size` 用于对两镜像之间的 commit 列表分页，可选，设置时必须
大于 0（SDK 会在本地校验并快速失败）。返回单个 `models.ImageDiffData`
对象：`commit_a`/`commit_b` 按服务端判定的旧/新角色返回（不保证与
入参 A/B 顺序对应），`total_commits` 是分页前的 commit 总数，
`commits` 是当前页的 commit 列表（含新侧 Commit、不含旧侧）。

```go
diff, err := sdk.Image.CompareImages(&models.ImageDiffReq{
	ImgFullnameA: "registry.example.com/project/image:v1",
	ImgFullnameB: "registry.example.com/project/image:v2",
})
if err != nil {
	return err
}
fmt.Printf("repo %s: %d commits between images\n", diff.GitRepo, diff.TotalCommits)
```

## OCI 镜像打标

通过 `sdk.Image.LabelImage` 给镜像写入测试结论（首次打标、改标、补充备注
共用同一接口），通过 `sdk.Image.ListImageLabelHistory` 按 `image_id` 查询
打标历史。打标需要打标角色（没有角色的账号返回 403），历史查询登录即可。

调用约定：

- `img_fullname` 必须写完整名称（project、repository 与库里一字不差）并带
  校验码或 tag。镜像查询接口支持片段匹配，打标不支持，片段写法会被拒绝。
- `labels` 只含本次要写的键；改标（结论会变化）时 `comment` 必填。
  SDK 在本地校验必填项和备注长度（500 字），格式规则由服务端判定。
- 返回的 `action` 有四种：`created`（首次打标）、`updated`（改标）、
  `commented`（只补充备注）、`unchanged`（无变化，含安全重试）。
  不要把 `unchanged` 当成失败；网络超时后可以直接重试。
- 打标后核对响应里的 `digest` 是不是想要的镜像；`image_id` 记下来查历史用。
- 镜像列表 `ListImages` 的每条 `ImageInfo` 带 `Label` 字段，未打标时为
  `nil`，表示"未打标"，不等于"不通过"。

```go
resp, err := sdk.Image.LabelImage(&models.ImageLabelReq{
    ImgFullname:      "docker.minieye.tech/devops/infra-guard-api@sha256:a5191334...",
    TagSchemaVersion: models.TagSchemaVersionV030,
    Labels:           map[string]string{"gate.L2": "PASS"},
    Comment:          "HIL 回归全部通过，报告 TR-HIL-1215-03",
})
if err != nil {
    return err
}
fmt.Printf("action=%s digest=%s\n", resp.Action, resp.Digest)

history, err := sdk.Image.ListImageLabelHistory(&models.ImageLabelHistoryReq{
    ImageID: resp.ImageID,
})
if err != nil {
    return err
}
```

打标失败按 HTTP 状态码和 `code` 判定（SDK 已映射为 sentinel，用 `errors.Is`
判定），不要对 `msg` 做字符串匹配，`msg` 只给人看：

| sentinel（`intranet.` 前缀引用） | HTTP | code | 含义 |
|---|---|---|---|
| `ErrImageLabelInvalidRequest` | 400 | 1 | 请求有问题，具体原因看 `err.Message` |
| `ErrImageLabelUnauthorized` | 401 | 2 | 未登录或令牌无效 |
| `ErrImageLabelForbidden` | 403 | 3 | 账号没有打标角色 |
| `ErrImageLabelImageNotFound` | 404 | 4 | 镜像不存在（历史查询含"没有标签"） |
| `ErrImageLabelDependencyFailure` | 500 | 5 | 依赖故障，可稍后重试 |

`SDKError.ServerCode` 保留服务端原始 code（1-6）；依赖故障以外的 500 没有
专用 sentinel，落入通用 API 错误。

接口的完整字段说明、错误 msg 词汇表和使用场景（测试通过打标、不通过打标、
改标、同名 tag 再打标）见 intranet 仓库的《镜像打标接口与使用指南》。

## 错误处理

SDK 返回的主要是 `*utils.SDKError`：

```go
resp, err := sdk.User.GetUserInfo()
if err != nil {
	if sdkErr, ok := err.(*utils.SDKError); ok {
		fmt.Printf("sdk error: %s\n", sdkErr.Error())
	}
	return err
}
_ = resp
```

## 按场景查看专题文档

- Claw Skill 能力: [claw-skill-usage.md](./claw-skill-usage.md)
- 制品能力: [artifact_usage.md](./artifact_usage.md)
- ApiKey 能力: [apikey-usage.md](./apikey-usage.md)
- 架构说明: [architecture.md](./architecture.md)
