import { request } from '../api'
import type { Formation, FormationInput, FormationOption, FormationPage, FormationPreviewResult, FormationQuery, Place } from './types'
export const formationPlaces = async () => (await request<{ items: Place[] }>('/formations/places')).items
export const listFormations = (query: FormationQuery) => {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) if (value !== '' && value !== undefined) params.set(key, String(value))
  return request<FormationPage>(`/formations?${params}`)
}
export const formationOptions = async () => (await request<{ items: FormationOption[] }>('/formations/options')).items
export const getFormation = (id: number) => request<Formation>(`/formations/${id}`)
export const saveFormation = (id: number | null, input: FormationInput) => request<Formation>(id === null ? '/formations' : `/formations/${id}`, id === null ? 'POST' : 'PUT', input)
export const copyFormation = (id: number) => request<Formation>(`/formations/${id}/copy`, 'POST', {})
export const deleteFormation = (id: number) => request<void>(`/formations/${id}`, 'DELETE')
export const previewFormations = (left_id: number, right_id: number, base_attributes: import('../attributes').Attributes) => request<FormationPreviewResult>('/formations/preview', 'POST', { left_id, right_id, base_attributes })
