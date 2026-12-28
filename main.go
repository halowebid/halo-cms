package main

import (
	laravel "go.laravel.com"

	"github.com/yopem/halo-cms/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
