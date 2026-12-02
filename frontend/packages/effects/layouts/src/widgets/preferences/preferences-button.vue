<script lang="ts" setup>
import { useTemplateRef } from 'vue';

import { Settings } from '@vben/icons';

import { VbenIconButton } from '@vben-core/shadcn-ui';

import Preferences from './preferences.vue';

const emit = defineEmits<{ clearPreferencesAndLogout: [] }>();

// 插槽按钮替换了 Preferences 内置触发器，需要自己把点击接到抽屉的 open 上
const refPreferences = useTemplateRef('refPreferences');

function clearPreferencesAndLogout() {
  emit('clearPreferencesAndLogout');
}

function handleOpenPreferences() {
  refPreferences.value?.open();
}
</script>
<template>
  <Preferences
    ref="refPreferences"
    @clear-preferences-and-logout="clearPreferencesAndLogout"
  >
    <VbenIconButton
      class="hover:animate-[shrink_0.3s_ease-in-out]"
      @click="handleOpenPreferences"
    >
      <Settings class="size-4 text-foreground" />
    </VbenIconButton>
  </Preferences>
</template>
