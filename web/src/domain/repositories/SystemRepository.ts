import { SystemFeatures } from '../entities/SystemFeatures';
import { SystemInfo } from '../entities/SystemInfo';

export interface SystemRepository {
  getInfo(): Promise<SystemInfo>;
  getFeatures(): Promise<SystemFeatures>;
}
