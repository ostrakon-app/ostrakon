import { Pane, CreatePaneRequest, UpdatePaneRequest } from '../entities/Pane';

export interface PaneRepository {
  listByTrigger(triggerId: string): Promise<Pane[]>;
  listByGroup(groupId: string): Promise<Pane[]>;
  listPinned(): Promise<Pane[]>;
  create(data: CreatePaneRequest): Promise<Pane>;
  update(id: string, data: UpdatePaneRequest): Promise<Pane>;
  delete(id: string): Promise<void>;
  pin(id: string, pinned?: boolean): Promise<Pane>;
}
