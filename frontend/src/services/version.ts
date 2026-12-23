/** 后端版本信息接口:供左上角展示后端版本与 git 提交信息。 */
import { request } from '@/services/http'

export interface BackendVersion {
  version: string
  git_commit: string
  git_tag: string
  build_time: string
}

export function getBackendVersion(): Promise<BackendVersion> {
  return request<BackendVersion>('/v1/version')
}
