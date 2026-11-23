// Swagger 文档生成专用文件：swag init 的通用信息载体与响应模型定义
// 再生成命令：make swagger（输入目录 internal/handler/api，产物 docs/，运行时不承载业务逻辑）
package api

import (
	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

// Swagger 通用信息与安全定义（不带 @Router 的注解块会被 swag 识别为文档头部信息）
//
// @title                         代理端 API（/api）
// @version                       1.0
// @description                   代理端接口文档：三方登录 / 注销 / 代理资料 / 收益与积分变动 / 名下用户充值记录 / 提现申请与历史。
// @description                   统一响应体 {code, message, time, data}，HTTP 恒为 200：code=0 成功、code=1 业务失败；
// @description                   业务码 401 表示未登录（data.type=need_login），需携带 Authorization: Bearer <token> 访问受保护接口。
// @BasePath                      /
// @securityDefinitions.apikey    BearerAuth
// @in                            header
// @name                          Authorization
// @description                   Bearer 认证，请求头格式：Authorization: Bearer <token>
func swaggerDoc() {}

// Envelope 统一响应体（无 data 场景）
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Time    int64  `json:"time"`
}

// loginResp 登录成功响应
type loginResp struct {
	Envelope
	Data dto.AgentLoginResponse `json:"data"`
}

// statsResp 代理统计响应
type statsResp struct {
	Envelope
	Data dto.AgentStats `json:"data"`
}

// profileResp 代理资料响应
type profileResp struct {
	Envelope
	Data dto.AgentProfile `json:"data"`
}

// balanceListData 收益变动记录分页数据
type balanceListData struct {
	List  []model.PromotionAgentBalancelog `json:"list"`
	Total int64                            `json:"total"`
}

// balanceListResp 收益变动记录响应
type balanceListResp struct {
	Envelope
	Data balanceListData `json:"data"`
}

// scoreListData 积分变动记录分页数据
type scoreListData struct {
	List  []model.PromotionAgentScoreLog `json:"list"`
	Total int64                          `json:"total"`
}

// scoreListResp 积分变动记录响应
type scoreListResp struct {
	Envelope
	Data scoreListData `json:"data"`
}

// rechargeListData 充值记录分页数据
type rechargeListData struct {
	List  []dto.UserRechargeRow `json:"list"`
	Total int64                 `json:"total"`
}

// rechargeListResp 充值记录响应
type rechargeListResp struct {
	Envelope
	Data rechargeListData `json:"data"`
}

// withdrawRuleResp 提现须知响应
type withdrawRuleResp struct {
	Envelope
	Data dto.AgentWithdrawRule `json:"data"`
}

// withdrawApplyResp 提现申请响应
type withdrawApplyResp struct {
	Envelope
	Data dto.WithdrawApplyResponse `json:"data"`
}

// withdrawUserListData 提现目标用户候选数据
type withdrawUserListData struct {
	List []dto.WithdrawUserOption `json:"list"`
}

// withdrawUserListResp 提现目标用户检索响应
type withdrawUserListResp struct {
	Envelope
	Data withdrawUserListData `json:"data"`
}

// withdrawListData 提现历史分页数据
type withdrawListData struct {
	List  []model.PromotionAgentWithdraw `json:"list"`
	Total int64                          `json:"total"`
}

// withdrawListResp 提现历史响应
type withdrawListResp struct {
	Envelope
	Data withdrawListData `json:"data"`
}
