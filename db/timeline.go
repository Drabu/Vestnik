package db

import (
	"context"

	"schedular/models"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

func (c *Neo4jClient) GetAllTimelinesForDate(ctx context.Context, date string) ([]models.Timeline, error) {
	session := c.Driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)

	result, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (interface{}, error) {
		query := `
			MATCH (u:User)-[:HAS_TIMELINE]->(t:Timeline {date: $date})
			OPTIONAL MATCH (t)-[r:HAS_EVENT|HAS_COMPOUND_EVENT]->(e:Event)
			OPTIONAL MATCH (h:Habit {id: e.habitId})
			RETURN t, u.id as userId, u.timezone as userTimezone, collect({
				event: e,
				habit: h,
				relType: type(r)
			}) as events
		`
		result, err := tx.Run(ctx, query, map[string]interface{}{"date": date})
		if err != nil {
			return nil, err
		}

		var timelines []models.Timeline
		for result.Next(ctx) {
			record := result.Record()
			timelineNode := record.Values[0].(neo4j.Node)
			userID := record.Values[1].(string)
			userTimezone := ""
			if tz, ok := record.Values[2].(string); ok {
				userTimezone = tz
			}
			eventsData := record.Values[3].([]interface{})

			timeline := nodeToTimeline(timelineNode)
			timeline.UserID = userID
			timeline.UserTimezone = userTimezone

			for _, eventData := range eventsData {
				eventMap := eventData.(map[string]interface{})
				if eventMap["event"] == nil {
					continue
				}
				eventNode := eventMap["event"].(neo4j.Node)
				var habit *models.Habit
				if eventMap["habit"] != nil {
					habitNode := eventMap["habit"].(neo4j.Node)
					habit = nodeToHabit(habitNode)
				}
				relType := ""
				if eventMap["relType"] != nil {
					relType = eventMap["relType"].(string)
				}
				entry := nodeToTimelineEntry(eventNode, habit, relType)
				timeline.Entries = append(timeline.Entries, entry)
			}

			timelines = append(timelines, *timeline)
		}

		return timelines, nil
	})

	if err != nil {
		return nil, err
	}
	return result.([]models.Timeline), nil
}

func nodeToTimeline(node neo4j.Node) *models.Timeline {
	props := node.Props
	id := ""
	if v, ok := props["id"].(string); ok {
		id = v
	}
	date := ""
	if v, ok := props["date"].(string); ok {
		date = v
	}
	createdAt := ""
	if v, ok := props["createdAt"].(string); ok {
		createdAt = v
	}
	updatedAt := ""
	if v, ok := props["updatedAt"].(string); ok {
		updatedAt = v
	}
	return &models.Timeline{
		ID:        id,
		Date:      date,
		Entries:   []models.TimelineEntry{},
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
}

func nodeToTimelineEntry(node neo4j.Node, habit *models.Habit, relType string) models.TimelineEntry {
	props := node.Props
	id := ""
	if v, ok := props["id"].(string); ok {
		id = v
	}
	habitId := ""
	if v, ok := props["habitId"].(string); ok {
		habitId = v
	}
	startMinutes := 0
	if v, ok := props["startMinutes"].(int64); ok {
		startMinutes = int(v)
	}
	durationMinutes := 0
	if v, ok := props["durationMinutes"].(int64); ok {
		durationMinutes = int(v)
	}
	points := 0
	if v, ok := props["points"].(int64); ok {
		points = int(v)
	}
	status := models.StatusNone
	if v, ok := props["completionStatus"].(string); ok {
		status = models.CompletionStatus(v)
	}
	notes := ""
	if v, ok := props["notes"].(string); ok {
		notes = v
	}
	isCompound := relType == "HAS_COMPOUND_EVENT"

	return models.TimelineEntry{
		ID:               id,
		HabitID:          habitId,
		Habit:            habit,
		StartMinutes:     startMinutes,
		DurationMinutes:  durationMinutes,
		Points:           points,
		CompletionStatus: status,
		Notes:            notes,
		IsCompound:       isCompound,
	}
}

func nodeToHabit(node neo4j.Node) *models.Habit {
	props := node.Props
	id := ""
	if v, ok := props["id"].(string); ok {
		id = v
	}
	title := ""
	if v, ok := props["title"].(string); ok {
		title = v
	}
	category := ""
	if v, ok := props["category"].(string); ok {
		category = v
	}
	icon := ""
	if v, ok := props["icon"].(string); ok {
		icon = v
	}
	description := ""
	if v, ok := props["description"].(string); ok {
		description = v
	}
	return &models.Habit{
		ID:          id,
		Title:       title,
		Category:    category,
		Icon:        icon,
		Description: description,
	}
}
