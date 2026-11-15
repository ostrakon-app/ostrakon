import React from 'react';
import { TriggerExploreTab } from '@/presentation/pages/triggers/TriggerExploreTab';
import { useGroupEventsExplorer } from './useGroupEventsExplorer';

// The builder aggregates the most recent events across the group's triggers.
const EXPLORE_EVENT_LIMIT = 200;
const EXPLORE_RANGE = '24h' as const;

interface GroupExploreTabProps {
  groupId: string;
  color: string;
}

/** The Explore builder scoped to a group: same component as the trigger tab. */
export const GroupExploreTab: React.FC<GroupExploreTabProps> = ({ groupId, color }) => {
  const { events, schema, isLoading } = useGroupEventsExplorer(groupId, {
    limitPerTrigger: EXPLORE_EVENT_LIMIT,
  });

  return (
    <TriggerExploreTab
      events={events}
      metadataSchema={schema}
      color={color}
      isLoading={isLoading}
      timeRange={EXPLORE_RANGE}
      scope={{ type: 'group', id: groupId }}
    />
  );
};
