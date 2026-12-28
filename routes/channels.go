package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Channels(channel *routing.Channels) {
	channel.PrivateRequest("example-channel", func(*web.Request) (bool, error) {
		return true, nil
	})
}
