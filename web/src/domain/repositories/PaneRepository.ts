import { Pane, PaneScopeType, CreatePaneRequest, UpdatePaneRequest } from '../entities/Pane';

export interface PaneRepository {
  listByTrigger(triggerId: string): Promise<Pane[]>;
  listByGroup(groupId: string): Promise<Pane[]>;
  listPinned(): Promise<Pane[]>;
  create(data: CreatePaneRequest): Promise<Pane>;
  update(id: string, data: UpdatePaneRequest): Promise<Pane>;
  delete(id: string): Promise<void>;
  reorder(scopeType: PaneScopeType, scopeId: string, paneIds: string[]): Promise<Pane[]>;
  pin(id: string, pinned?: boolean): Promise<Pane>;
}
