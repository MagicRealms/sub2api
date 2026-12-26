import type { Component, InjectionKey, ShallowRef } from 'vue'

// AppLayout lives inside each lazy view. Its sidebar belongs to the application
// so that navigating between workspaces preserves scroll, focus and animation.
export const workspaceSidebarKey: InjectionKey<ShallowRef<Component | null>> = Symbol('workspaceSidebar')
