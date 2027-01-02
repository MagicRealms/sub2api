<template>
  <div v-if="customer && view" class="member-intro">
    <div class="intro-content">
      <MemberEntry variant="hero" />
      <slot />
    </div>
  </div>
  <slot v-else />
</template>

<script setup lang="ts">
import MemberEntry from './MemberEntry.vue'
import { useMembership } from './useMembership'

const { customer, view } = useMembership()
</script>

<style scoped>
.member-intro { display: flex; align-items: center; min-width: 0; flex: 1; position: relative; z-index: 1; container: member-intro / inline-size; }
.intro-content { width: 100%; display: flex; align-items: center; }
@container member-intro (max-width: 410px) {
  .intro-content { flex-direction: column; align-items: stretch; }
}
</style>
