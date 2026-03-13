<script setup>
import { RouterView } from 'vue-router'
import AppLayout from './components/AppLayout.vue'
import { useAuthStore } from './stores/auth'
import { useRoute } from 'vue-router'

const auth = useAuthStore()
const route = useRoute()
</script>

<template>
  <AppLayout v-if="!route.meta.public">
    <RouterView />
  </AppLayout>
  <RouterView v-else />
</template>
