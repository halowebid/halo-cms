package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&GenerateOpenAPI{},
	&Inspire{},
	&NotifyContact{},
	&ProcessReleases{},
	&RebuildProjections{},
	&RehearseWordPress{},
	&RunScheduledTasks{},
}
