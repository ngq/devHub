import { http } from './client';
import type { Role } from '@/perspectives';

interface Current {
  selected_perspectives: Role[];
  primary_perspective: Role | null;
}
interface Startup {
  startup_mode: 'fixed' | 'last';
  default_perspectives: Role[];
  default_primary: Role | null;
}
export interface PerspectiveRecord extends Current, Startup {
  onboarding_completed: boolean;
  revision: number;
}
export type PerspectivePatch = Partial<Omit<PerspectiveRecord, 'revision'>>;

const url = '/devhub/me/perspective';
export const perspectiveApi = {
  get: (signal: AbortSignal) => http.get<PerspectiveRecord>(url, undefined, signal),
  update: (patch: PerspectivePatch, revision: number, signal: AbortSignal) =>
    http.post<PerspectiveRecord>(url, { ...patch, expected_revision: revision }, false, signal),
};
