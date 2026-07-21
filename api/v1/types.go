package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type ImageSpec struct {
	From         string   `json:"from"`
	Instructions []string `json:"instructions,omitempty"`
	AutoRebuild  bool     `json:"autoRebuild,omitempty"`
}

type ImagePhase string

const (
	PhasePending  ImagePhase = "Pending"
	PhaseBuilding ImagePhase = "Building"
	PhaseReady    ImagePhase = "Ready"
	PhaseFailed   ImagePhase = "Failed"
)

type ImageStatus struct {
	Image       string       `json:"image,omitempty"`
	ContentHash string       `json:"contentHash,omitempty"`
	BaseDigest  string       `json:"baseDigest,omitempty"`
	Phase       ImagePhase   `json:"phase,omitempty"`
	Message     string       `json:"message,omitempty"`
	LastBuild   *metav1.Time `json:"lastBuild,omitempty"`
	LastChecked *metav1.Time `json:"lastChecked,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
type Image struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ImageSpec   `json:"spec,omitempty"`
	Status ImageStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type ImageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Image `json:"items"`
}
