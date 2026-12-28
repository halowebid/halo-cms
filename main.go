package main

import (
	laravel "go.laravel.com"

	"github.com/halowebid/halo-cms/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
