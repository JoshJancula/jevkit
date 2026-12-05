package agents

import "context"

type runtimeBase struct{}

func (runtimeBase) HandleStop(context.Context, Request) (Response, error) {
	return Response{Body: []byte("{}")}, nil
}
