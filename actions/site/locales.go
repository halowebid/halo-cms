package site

import (
	"context"
	"errors"
	"net/url"

	"github.com/halowebid/halo-cms/actions/entries"
	"github.com/halowebid/halo-cms/models"
)

type LocaleAlternate struct {
	Locale string `json:"locale"`
	URL    string `json:"url"`
}

func LocalizedPath(path, locale, defaultLocale string) string {
	if locale == "" || locale == defaultLocale {
		return path
	}
	return path + "?" + url.Values{"locale": {locale}}.Encode()
}

func PublishedAlternates(ctx context.Context, pt models.PostType, documentID, base string) ([]LocaleAlternate, error) {
	alternates := []LocaleAlternate{}
	for _, locale := range pt.Locales {
		path := "/content/" + url.PathEscape(pt.Key)
		if documentID == "" {
			_, items, err := entries.ListPublishedByType(ctx, pt.Key, locale)
			if err != nil {
				return nil, err
			}
			if len(items) == 0 {
				continue
			}
		} else {
			doc, err := entries.GetPublishedBySlug(ctx, pt.Key, documentID, locale)
			if errors.Is(err, models.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if doc.DocumentID != documentID {
				continue
			}
			path += "/" + url.PathEscape(doc.Slug)
		}
		alternates = append(alternates, LocaleAlternate{Locale: locale, URL: base + LocalizedPath(path, locale, pt.DefaultLocale)})
	}
	return alternates, nil
}
