package handler

import (
	"context"
	"errors"
	"net/http"
)

const (
	RouteInfoContextkey = "RouteInfo"
)

type RouteInfo struct {
	Service string
	Method  string
	Path    string
}

// 在ctx中添加路由信息
func RouteInfoHandler(serviceName, method, path string) func(http.Handler) http.Handler {
	info := &RouteInfo{
		Service: serviceName,
		Method:  method,
		Path:    path,
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 添加路由信息到ctx
			ctx := context.WithValue(r.Context(), RouteInfoContextkey, info)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// 从ctx中获取路由信息
func GetRouteInfoFromContext(ctx context.Context) (*RouteInfo, error) {
	value := ctx.Value(RouteInfoContextkey)
	if value == nil {
		return nil, errors.New("no RouteInfo in context")
	}

	info, ok := value.(*RouteInfo)
	if !ok {
		return nil, errors.New("invalid RouteInfo in context")
	}

	return info, nil
}
