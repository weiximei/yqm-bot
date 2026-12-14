package ai

import "context"

// DeliveryReviewer 是支持在独立文本请求中复核公开交付结果的连接。
type DeliveryReviewer interface {
	// ReviewDelivery 仅使用给定文本，调用方提供独立的取消和输出上限。
	ReviewDelivery(context.Context, []Text, func(string) error) error
}
