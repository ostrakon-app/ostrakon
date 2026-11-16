import React from 'react';
import { useEventsExplorer } from '@/presentation/pages/events/useEventsExplorer';
import { TriggerExploreTab } from '@/presentation/pages/triggers/TriggerExploreTab';

// The builder aggregates the most recent events across the group's triggers (one request, server max).
const EXPLORE_EVENT_LIMIT = 200;
const EXPLORE_RANGE = '24h' as const;

interface GroupExploreTabProps {
  groupId: string;
  color: string;
}

/** The Explore builder scoped to a group: same component as the trigger tab. */
export const GroupExploreTab: React.FC<GroupExploreTabProps> = ({ groupId, color }) => {
  const { events, schema, isLoadingEvents } = useEventsExplorer(
    { groupId },
    { timeRange: EXPLORE_RANGE, limit: EXPLORE_EVENT_LIMIT },
  );

  return (
    <TriggerExploreTab
      events={events}
      metadataSchema={{ triggerId: groupId, ...schema }}
      color={color}
      isLoading={isLoadingEvents}
      timeRange={EXPLORE_RANGE}
      scope={{ type: 'group', id: groupId }}
    />
  );
};
