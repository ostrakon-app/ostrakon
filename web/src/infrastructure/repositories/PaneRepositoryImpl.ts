import { Pane, PaneScopeType, CreatePaneRequest, UpdatePaneRequest } from '../../domain/entities/Pane';
import { PaneRepository } from '../../domain/repositories/PaneRepository';
import { paneApi } from '../api/paneApi';

export class PaneRepositoryImpl implements PaneRepository {
  async listByTrigger(triggerId: string): Promise<Pane[]> {
    return paneApi.listByTrigger(triggerId);
  }

  async listByGroup(groupId: string): Promise<Pane[]> {
    return paneApi.listByGroup(groupId);
  }

  async listPinned(): Promise<Pane[]> {
    return paneApi.listPinned();
  }

  async create(data: CreatePaneRequest): Promise<Pane> {
    return paneApi.create(data);
  }

  async update(id: string, data: UpdatePaneRequest): Promise<Pane> {
    return paneApi.update(id, data);
  }

  async delete(id: string): Promise<void> {
    await paneApi.delete(id);
  }

  async reorder(scopeType: PaneScopeType, scopeId: string, paneIds: string[]): Promise<Pane[]> {
    return paneApi.reorder(scopeType, scopeId, paneIds);
  }

  async pin(id: string, pinned?: boolean): Promise<Pane> {
    return paneApi.pin(id, pinned);
  }
}

export const paneRepository = new PaneRepositoryImpl();
