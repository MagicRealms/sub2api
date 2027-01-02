<template>
  <div class="account-tools flex flex-wrap items-center gap-2">
    <slot name="before"></slot>
    <button @click="$emit('refresh')" :disabled="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" class="btn btn-secondary">
      <Icon name="refresh" size="md" :class="[loading ? 'animate-spin' : '']" />
    </button>
    <slot name="after"></slot>
    <slot name="beforeCreate"></slot>
    <button @click="$emit('create')" class="btn btn-primary gap-1.5"><Icon name="plus" size="sm" />{{ t('admin.accounts.createAccount') }}</button>
    <slot name="afterCreate"></slot>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps(['loading'])
defineEmits(['refresh', 'create'])

const { t } = useI18n()
</script>
