/** 路由懒加载占位：整页居中的加载态，避免只显示左上角一行文字。 */
export function PageLoading() {
  return (
    <div className="app-page-loading" role="status" aria-live="polite">
      <span className="app-page-spinner" aria-hidden="true" />
      <span>正在加载页面…</span>
    </div>
  )
}
