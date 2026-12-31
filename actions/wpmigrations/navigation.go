package wpmigrations

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
	"strings"
)

type NavigationImport struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Location string `json:"location"`
	Classic  string `json:"classic"`
	Blocks   string `json:"blocks"`
}

func ImportNavigation(ctx context.Context, siteID string, input NavigationImport) error {
	if (strings.TrimSpace(input.Classic) == "") == (strings.TrimSpace(input.Blocks) == "") {
		return fmt.Errorf("%w: submit one navigation format", models.ErrInvalid)
	}
	plan, err := loadPlan(ctx, siteID)
	if err != nil {
		return err
	}
	targets := map[string]string{}
	for _, rule := range plan.mapping.Types {
		target, ok := plan.targets[rule.TargetTypeID]
		if !ok {
			continue
		}
		posts, _ := translationPosts(plan.snapshot, plan.mapping, target, rule.SourcePostType)
		for _, post := range posts {
			record := plan.existing[recordKey(post.Type, post.ID, migrationLocale(target, post))]
			if post.Status == "publish" && record.PublishedID != "" && record.PublishedID == record.LastDraftID {
				targets[post.ID] = "/content/" + target.Key + "/" + record.DocumentID
			}
		}
	}
	var problems []string
	loc := strings.ToLower(strings.TrimSpace(input.Location))
	if loc != "" && loc != "header" && loc != "footer" && loc != "custom" {
		problems = append(problems, fmt.Sprintf("unknown theme location %q (allowed: header, footer, custom)", input.Location))
	}
	var items []models.MenuItem
	if strings.TrimSpace(input.Classic) != "" {
		var links []site.WordPressClassicMenuItem
		if json.Unmarshal([]byte(input.Classic), &links) != nil || len(links) == 0 {
			problems = append(problems, "submit a classic menu array")
		} else {
			items, err = site.ConvertWordPressClassicNavigation(links, targets)
			if err != nil {
				problems = append(problems, err.Error())
			}
		}
	} else {
		items, err = site.ConvertWordPressBlockNavigation(input.Blocks, targets)
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", models.ErrInvalid, strings.Join(problems, "; "))
	}
	_, err = site.SaveMenu(ctx, site.SaveMenuInput{Key: input.Key, Name: input.Name, Location: input.Location, Items: items, CreateOnly: true})
	return err
}
