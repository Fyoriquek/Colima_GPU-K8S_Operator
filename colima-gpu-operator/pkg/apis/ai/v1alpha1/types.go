package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)


// desired state of an OllamaModel

type OllamaModelSpec struct {
	ModelName 	string `json:"modelName"`
	ReclaimPolicy	string `json:"reclaimPolicy,omitempty"` //delete by default.. else, retain
}

// observed state of an OllamaModel

type OllamaModelStatus struct {
	Phase   string `json:"phase,omitempty"`
	Message string `json:"message,omitempty"`
}

// Schema for the Ollama models APIS

type OllamaModel struct {
	metav1.TypeMeta			`json:",inline"`
	metav1.ObjectMeta		`json:"metadata,omitempty"`
	Spec	OllamaModelSpec		`json:"spec,omitempty"`
	Status	OllamaModelStatus	`json:"status,omitempty"`
}

//list of Ollama models

type OllamaModelList struct{
	metav1.TypeMeta			`json:",inline"`
	metav1.ListMeta 		`json::"metadata,omitempty"`
	Items		[]OllamaModel	`json:"items"` 
}

// copy of all properties of OllamaModel into another instance

func (in *OllamaModel) DeepCopyInto(out *OllamaModel){
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	out.Spec = in.Spec
	out.Status = in.Status
}


//creation of new OllamaModel copy

func (in *OllamaModel) DeepCopy() *OllamaModel{
	if in == nil{
		return nil
	}
	out := new(OllamaModel)
	in.DeepCopyInto(out)
	return out
}


// object to  implement runtime.Object

func (in *OllamaModel) DeepCopyObject() runtime.Object{
	if c:= in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// copy of all properties of OllamaModelList into another instance

func (in *OllamaModelList) DeepCopyInto(out *OllamaModelList) {
        *out = *in
        out.TypeMeta = in.TypeMeta
        in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil{
		in, out := &in.Items, &out.Items
		*out = make([]OllamaModel, len(*in))
		for i := range *in{
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}

}

// creation of a new OllamaModelList copy

func (in *OllamaModelList) DeepCopy() *OllamaModelList{
	if in==nil {
		return nil
	}
	out := new(OllamaModelList)
	in.DeepCopyInto(out)
	return out
}


// runtime.Object implementation

func (in *OllamaModelList) DeepCopyObject() runtime.Object{
        if c:= in.DeepCopy(); c != nil {
                return c
        }
        return nil
}


