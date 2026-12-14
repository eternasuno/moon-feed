package worker

import (
	"context"
	"fmt"
)

func dispatch(ctx context.Context, host ParentHost, req call) (response reply, localErr error) {
	defer func() {
		if failure := recover(); failure != nil {
			localErr = fmt.Errorf("worker host method %d panicked: %v", req.Method, failure)
		}
	}()

	var err error
	switch req.Method {
	case methodCacheGet:
		response.Data, response.Found, err = host.CacheGet(ctx, req.Key)
	case methodCachePut:
		response.Stored, err = host.CachePut(ctx, req.Key, req.Data)
	case methodLLM:
		response.Text, err = host.LLM(ctx, req.LLM)
	case methodDecide:
		response.Data, err = host.Decide(ctx, req.Decide)
	default:
		return reply{}, fmt.Errorf("unknown worker method %d", req.Method)
	}

	if err != nil {
		return reply{Failed: true, Err: err.Error()}, nil
	}

	return response, nil
}
