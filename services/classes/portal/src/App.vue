<template>
  <div id="app">
    <router-view />
  </div>
</template>

<script setup lang="ts">
</script>

<style>
@import '@/assets/opencloud-theme.css';

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  font-family: var(--oc-font-family);
  background-color: var(--oc-role-surface-container-low);
  color: var(--oc-role-on-surface);
  min-height: 100vh;
}

#app {
  min-height: 100vh;
}
</style>
